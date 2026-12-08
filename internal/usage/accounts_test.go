package usage

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestAccountResolutionKeepsHistoryAndFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.sqlite")
	s, err := OpenDaily(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	r := sample("explicit", "synthetic-client", "codex")
	r.AuthID, r.AuthIndex = "fixture-account", ""
	ingest(t, s, r)
	// Recreate the v0.1.21 bucket whose account ID is the hash of the bare index.
	r.RequestID, r.AuthID = "old-index-only", "fixture-index"
	ingest(t, s, r)
	if _, err = s.db.Exec("DROP INDEX accounts_resolved; ALTER TABLE accounts DROP COLUMN canonical_id"); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenDaily(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	f := window(t)
	before, err := s.Summary(f)
	if err != nil {
		t.Fatal(err)
	}
	primary := s.fingerprint("account", "codex", "fixture-account")
	old := s.fingerprint("account", "codex", "fixture-index")
	meta := []AccountInput{{Provider: "codex", ID: "fixture-account", AuthIndex: "fixture-index", Label: "First account"}}
	for i := 0; i < 2; i++ {
		if err = s.SyncAccounts(meta); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{primary, old, "index:" + old} {
		f.Account = id
		got, err := s.Summary(f)
		if err != nil || !reflect.DeepEqual(got, before) {
			t.Fatalf("changed totals: %+v, %v", got, err)
		}
		g, err := s.Groups(f, "accounts")
		if err != nil || len(g) != 1 || g[0].ID != primary || g[0].Name != meta[0].Label || g[0].Calls != 2 {
			t.Fatal(g, err)
		}
		rows, n, err := s.DailyRows(f)
		if err != nil || n != 1 || len(rows) != 1 || rows[0].Account != meta[0].Label || !reflect.DeepEqual(rows[0].Totals, before) {
			t.Fatal(rows, n, err)
		}
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenDaily(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	r.RequestID, r.AuthID, r.AuthIndex = "new-index-only", "", "fixture-index"
	ingest(t, s, r)
	if inserted, err := s.Ingest(r); err != nil || inserted {
		t.Fatal(inserted, err)
	}
	g, err := s.Groups(f, "accounts")
	if err != nil || len(g) != 1 || g[0].Total != 450 || g[0].Name != meta[0].Label {
		t.Fatal(g, err)
	}
}

func TestAccountLinksOnDeliveryEarlySyncAndConflicts(t *testing.T) {
	s, err := OpenDaily(filepath.Join(t.TempDir(), "early.sqlite"), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.SyncAccounts([]AccountInput{{ID: "alpha", Provider: "codex", Label: "A"}}); err != nil {
		t.Fatal(err)
	}
	r := sample("index-only", "synthetic-client", "codex")
	r.AuthID, r.AuthIndex = "", "shared"
	ingest(t, s, r)
	r.AuthID, r.RequestID = "alpha", "paired"
	ingest(t, s, r)
	f := window(t)
	g, err := s.Groups(f, "accounts")
	if err != nil || len(g) != 1 || g[0].Name != "A" || g[0].Total != 300 {
		t.Fatal(g, err)
	}
	// A second credential with the same index invalidates the earlier inference.
	// Its explicit records and alpha's explicit records keep their identities.
	r.AuthID, r.RequestID = "beta", "second"
	ingest(t, s, r)
	if err = s.SyncAccounts([]AccountInput{{ID: "beta", AuthIndex: "shared", Provider: "codex", Label: "B"},
		{ID: "alpha", AuthIndex: "shared", Provider: "codex", Label: "A"}}); err != nil {
		t.Fatal(err)
	}
	r.AuthID, r.RequestID = "shared", "explicit-equals-index"
	r.AuthIndex = ""
	ingest(t, s, r)
	r.AuthID, r.AuthIndex, r.RequestID = "", "shared", "later-index-only"
	ingest(t, s, r)
	r.Provider, r.RequestID = "gemini", "different-provider"
	ingest(t, s, r)
	g, err = s.Groups(f, "accounts")
	if err != nil || len(g) != 5 {
		t.Fatal(g, err)
	}
	for _, row := range g {
		want := int64(150)
		if row.ID == "index:"+s.fingerprint("account", "codex", "shared") {
			want = 300
		}
		if row.Total != want {
			t.Fatalf("wrong account allocation: %+v", row)
		}
	}
	total, err := s.Summary(f)
	if err != nil || total.Calls != 6 || total.Total != 900 {
		t.Fatal(total, err)
	}
}
