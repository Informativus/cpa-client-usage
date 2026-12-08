package usage

import (
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDailyMigrationPreservesAllStatisticsAndDropsExecutionRows(t *testing.T) {
	legacy, path := testStore(t)
	start := time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC) // Shanghai midnight
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 80; i++ {
		r := sample(fmt.Sprintf("migration-%d", i), "synthetic-migration-client", "codex")
		r.RequestedAt = start.Add(time.Duration(i) * time.Hour)
		if i%3 == 0 {
			r.Provider = "gemini"
			r.Model = "gemini-pro"
		}
		if i%4 == 0 {
			r.Failed = true
			r.Failure.StatusCode = 429
		}
		if i%8 == 0 {
			r.Detail.TotalTokens = 0
		}
		if i%3 == 0 {
			r.Stream = false
		}
		ingest(t, legacy, r)
	}
	keys := []KeyInput{{Key: "synthetic-migration-client", Name: "Preserved remark"}}
	if err = legacy.SyncKeys(keys); err != nil {
		t.Fatal(err)
	}
	base := window(t)
	filters := []Filter{base}
	for _, value := range []string{"codex", "gemini"} {
		f := base
		f.Provider = value
		filters = append(filters, f)
	}
	filtered := base
	filtered.Status = "failed"
	filtered.FailureBucket = "429"
	filters = append(filters, filtered)
	expected := make([]Totals, len(filters))
	for i, f := range filters {
		expected[i], err = legacy.Summary(f)
		if err != nil {
			t.Fatal(err)
		}
	}
	expectedTrend, err := legacy.Trend(base)
	if err != nil {
		t.Fatal(err)
	}
	id := legacy.ClientID(keys[0].Key, "", true)
	if err = legacy.Close(); err != nil {
		t.Fatal(err)
	}

	compact, err := OpenDaily(path, zone)
	if err != nil {
		t.Fatal(err)
	}
	defer compact.Close()
	for i, f := range filters {
		actual, e := compact.Summary(f)
		if e != nil || !reflect.DeepEqual(actual, expected[i]) {
			t.Fatalf("filter %d: %+v / %+v: %v", i, actual, expected[i], e)
		}
	}
	actualTrend, err := compact.Trend(base)
	if err != nil || !reflect.DeepEqual(actualTrend, expectedTrend) {
		t.Fatalf("trend differs: %v", err)
	}
	groups, err := compact.Groups(base, "clients")
	if err != nil || len(groups) != 1 || groups[0].ID != id || groups[0].Name != "Preserved remark" {
		t.Fatal(groups, err)
	}
	var rawTables, groupsCount int
	if err = compact.db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='events'").Scan(&rawTables); err != nil || rawTables != 0 {
		t.Fatal(rawTables, err)
	}
	if err = compact.db.QueryRow("SELECT COUNT(*) FROM daily_usage").Scan(&groupsCount); err != nil || groupsCount >= 80 {
		t.Fatal(groupsCount, err)
	}
}

func TestDailyStoreDedupClearAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daily.sqlite")
	s, err := OpenDaily(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	cutoff := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	r := sample("one", "synthetic-daily-client", "codex")
	r.RequestedAt = cutoff.Add(-time.Second)
	ingest(t, s, r)
	alias := r
	alias.RequestID = "two"
	alias.Alias = "private-request-alias"
	ingest(t, s, alias)
	if n, err := s.clearBefore(cutoff); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if n, err := s.clearBefore(cutoff); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenDaily(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if ok, err := s.Ingest(alias); ok || err != nil {
		t.Fatal(ok, err)
	}
	s.clock = func() time.Time { return cutoff.Add(time.Minute) }
	r.RequestID = "new"
	r.RequestedAt = cutoff.Add(time.Second)
	ingest(t, s, r)
	if ok, err := s.Ingest(r); ok || err != nil {
		t.Fatal(ok, err)
	}
	// Advance the arrival clock and submit a late, unique event. Slow
	// upstream requests must count even when their start time is old.
	s.clock = func() time.Time { return time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC) }
	next := r
	next.RequestID = "late-but-unique"
	next.RequestedAt = cutoff.Add(time.Second)
	ingest(t, s, next)
	got, err := s.Summary(window(t))
	if err != nil || got.Calls != 2 || got.Total != 300 {
		t.Fatal(got, err)
	}
	var fingerprints int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM recent_executions").Scan(&fingerprints); err != nil || fingerprints != 1 {
		t.Fatal(fingerprints, err)
	}
}

func TestDailyFilterRequiresCalendarDatesAndStoredZone(t *testing.T) {
	for _, q := range []url.Values{{"start": {"2026-12-06T01:00:00Z"}}, {"timezone": {"Asia/Shanghai"}}} {
		if _, err := ParseDailyFilter(q, time.Now(), "UTC"); err == nil {
			t.Fatal(q)
		}
	}
	f, err := ParseDailyFilter(url.Values{"start": {"2026-12-06"}, "end": {"2026-12-06"}, "bucket": {"hour"}}, time.Now(), "UTC")
	if err != nil || f.Bucket != "day" || f.End.Sub(f.Start) != 24*time.Hour {
		t.Fatal(f, err)
	}
}
