package usage

import (
	"fmt"
	"testing"
	"time"
)

func TestClearIsAtomicPreservesRemarksAndRejectsDelayedOldRecords(t *testing.T) {
	s, path := testStore(t)
	cutoff := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	record := sample("before-clear", "synthetic-clear-client", "codex")
	ingest(t, s, record)
	if err := s.SyncKeys([]KeyInput{{Key: record.APIKey, Name: "Keep this remark"}}); err != nil {
		t.Fatal(err)
	}
	id := s.ClientID(record.APIKey, "", true)
	if err := s.SyncAccounts([]AccountInput{{ID: record.AuthID, Provider: "codex", Label: "Keep account label"}}); err != nil {
		t.Fatal(err)
	}
	deleted, err := s.clearBefore(cutoff)
	if err != nil || deleted != 1 {
		t.Fatal(deleted, err)
	}
	got, err := s.Summary(window(t))
	if err != nil || got.Calls != 0 {
		t.Fatal(got, err)
	}
	groups, err := s.Groups(window(t), "clients")
	if err != nil || len(groups) != 1 || groups[0].Name != "Keep this remark" || groups[0].ID != id || groups[0].LastUsed != "" {
		t.Fatal(groups, err)
	}
	delayed := record
	delayed.RequestID = "delayed-before-clear"
	if ok, err := s.Ingest(delayed); err != nil || ok {
		t.Fatal("old queued event returned after clear", ok, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if ok, err := reopened.Ingest(delayed); err != nil || ok {
		t.Fatal("reset boundary lost on restart", ok, err)
	}
	fresh := record
	fresh.RequestID = "after-clear"
	fresh.RequestedAt = cutoff.Add(time.Nanosecond)
	if ok, err := reopened.Ingest(fresh); err != nil || !ok {
		t.Fatal(ok, err)
	}
	got, err = reopened.Summary(window(t))
	if err != nil || got.Calls != 1 || got.Total != 150 {
		t.Fatal(got, err)
	}
	accounts, err := reopened.Groups(window(t), "accounts")
	if err != nil || len(accounts) != 1 || accounts[0].Name != "Keep account label" {
		t.Fatal(accounts, err)
	}
	if reopened.ClientID(record.APIKey, "", true) != id {
		t.Fatal("clear changed client identity")
	}
}

func TestClearRollsBackOnFailure(t *testing.T) {
	s, _ := testStore(t)
	r := sample("preserve-on-failure", "synthetic-client", "codex")
	ingest(t, s, r)
	if _, err := s.db.Exec(`CREATE TRIGGER deny_clear BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT,'synthetic delete failure'); END;`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Clear(); err == nil {
		t.Fatal("clear should fail")
	}
	got, err := s.Summary(window(t))
	if err != nil || got.Calls != 1 || s.clearedBefore.Load() != 0 {
		t.Fatal(got, err)
	}
}

func TestConcurrentIngestionAcrossClearLosesNoNewEvents(t *testing.T) {
	s, _ := testStore(t)
	cutoff := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	reached, resume, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		for i := 0; i < 200; i++ {
			r := sample(fmt.Sprintf("writer-%d", i), "synthetic-concurrent-client", "codex")
			r.RequestedAt = cutoff.Add(time.Hour)
			if ok, err := s.Ingest(r); err != nil || !ok {
				done <- fmt.Errorf("write %d failed: %v", i, err)
				return
			}
			if i == 49 {
				close(reached)
				<-resume
			}
		}
		done <- nil
	}()
	select {
	case <-reached:
	case err := <-done:
		t.Fatal(err)
	}
	removed, err := s.clearBefore(cutoff)
	if err != nil || removed != 50 {
		close(resume)
		t.Fatal(removed, err)
	}
	close(resume)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	got, err := s.Summary(window(t))
	if err != nil || got.Calls != 150 || got.Total != 22500 {
		t.Fatal(got, err)
	}
	if _, err = s.db.Exec("PRAGMA integrity_check"); err != nil {
		t.Fatal(err)
	}
}
