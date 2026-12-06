package usage

import (
	"fmt"
	"math/rand/v2"
	"net/url"
	"testing"
	"time"
)

func TestMixedLedgerInvariants(t *testing.T) {
	s, path := testStore(t)
	rng := rand.New(rand.NewPCG(814, 2026))
	records := make([]Record, 400)
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	providers := []string{"codex", "gemini", "claude"}
	for i := range records {
		provider := providers[i%len(providers)]
		r := sample(fmt.Sprintf("matrix-%d", i), fmt.Sprintf("synthetic-matrix-key-%d", i%7), provider)
		r.Model = fmt.Sprintf("model-%d", i%4)
		r.AuthID = fmt.Sprintf("auth-%d", i%5)
		r.RequestedAt = base.Add(time.Duration(i) * 7 * time.Minute)
		r.Failed = i%11 == 0
		generate := i%5 != 0
		r.Generate = &generate
		read := int64(rng.IntN(30))
		r.Detail.CacheReadTokens = &read
		r.Detail.InputTokens = int64(rng.IntN(1000) + 30)
		r.Detail.OutputTokens = int64(rng.IntN(400) + 10)
		r.Detail.ReasoningTokens = 5
		r.Detail.TotalTokens = r.Detail.InputTokens + r.Detail.OutputTokens
		if provider == "gemini" {
			r.Detail.TotalTokens += 5
		}
		ingest(t, s, r)
		if i%3 == 0 {
			if inserted, err := s.Ingest(r); err != nil || inserted {
				t.Fatal("replay changed ledger", inserted, err)
			}
		}
		records[i] = r
	}
	for _, zone := range []string{"UTC", "Asia/Shanghai", "America/New_York", "Australia/Lord_Howe", "Pacific/Chatham"} {
		for _, kind := range []string{"all", "generate", "count"} {
			for _, provider := range []string{"", "codex", "gemini", "claude"} {
				for _, client := range []string{"", "synthetic-matrix-key-2"} {
					f, err := ParseFilter(url.Values{"start": {"2026-11-01"}, "end": {"2026-11-02"}, "kind": {kind}, "provider": {provider}}, time.Now(), zone)
					if err != nil {
						t.Fatal(err)
					}
					if client != "" {
						f.Client = s.ClientID(client, "", true)
					}
					var expectedCalls, expectedTotal int64
					for _, r := range records {
						if r.RequestedAt.Before(f.Start) || !r.RequestedAt.Before(f.End) || provider != "" && r.Provider != provider || client != "" && r.APIKey != client || kind == "generate" && !*r.Generate || kind == "count" && *r.Generate {
							continue
						}
						expectedCalls++
						expectedTotal += r.Detail.TotalTokens
					}
					totals, err := s.Summary(f)
					if err != nil || totals.Calls != expectedCalls || totals.Total != expectedTotal {
						t.Fatalf("summary mismatch %s/%s/%s/%s %+v expected=%d/%d %v", zone, kind, provider, client, totals, expectedCalls, expectedTotal, err)
					}
					for _, dim := range []string{"clients", "providers", "models", "accounts"} {
						groups, err := s.Groups(f, dim)
						if err != nil {
							t.Fatal(err)
						}
						var calls, total int64
						for _, g := range groups {
							calls += g.Calls
							total += g.Total
						}
						if calls != expectedCalls || total != expectedTotal {
							t.Fatalf("group mismatch %s %s %s", zone, kind, dim)
						}
					}
					for _, bucket := range []string{"day", "hour"} {
						f.Bucket = bucket
						buckets, err := s.Trend(f)
						if err != nil {
							t.Fatal(err)
						}
						var calls, total int64
						seen := map[string]bool{}
						for _, b := range buckets {
							calls += b.Calls
							total += b.Total
							if seen[b.At] {
								t.Fatal("duplicate trend bucket", b.At)
							}
							seen[b.At] = true
						}
						if calls != expectedCalls || total != expectedTotal {
							t.Fatalf("trend mismatch %s %s %s got=%d/%d expected=%d/%d", zone, kind, bucket, calls, total, expectedCalls, expectedTotal)
						}
					}
				}
			}
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var count int
	var integrity string
	if err = reopened.db.QueryRow("SELECT COUNT(*) FROM events").Scan(&count); err != nil || count != 400 {
		t.Fatal("restart lost events", count, err)
	}
	if err = reopened.db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatal(integrity, err)
	}
	rows, err := reopened.db.Query("PRAGMA foreign_key_check")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("foreign key inconsistency")
	}
	t.Log("PASS: 400 events, 134 replays, 120 filter combinations, four dimensions, two trend resolutions, restart and SQLite integrity")
}
