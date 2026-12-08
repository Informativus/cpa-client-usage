package usage

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSelectiveModelsAndStablePagingUseIndexes(t *testing.T) {
	s, err := OpenDaily(filepath.Join(t.TempDir(), "daily.sqlite"), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tc := range []struct{ query, index string }{
		{"SELECT COUNT(*) FROM daily_usage e WHERE " + strings.ReplaceAll(accountFilter, "?", "'fixture'") + " AND e.at>=0 AND e.at<9999999999999", "daily_account_at"},
		{"SELECT id FROM accounts WHERE COALESCE(canonical_id,id)='fixture'", "accounts_resolved"},
		{"SELECT COUNT(*) FROM daily_usage e WHERE model='m' AND at>0 AND at<9999999999999", "daily_model_at"},
		{"SELECT at FROM daily_usage e WHERE at>0 AND at<9999999999999 ORDER BY at DESC LIMIT 30", "PRIMARY KEY"},
	} {
		rows, err := s.db.Query("EXPLAIN QUERY PLAN " + tc.query)
		if err != nil {
			t.Fatal(err)
		}
		var plan string
		for rows.Next() {
			var a, b, c int
			var d string
			if err = rows.Scan(&a, &b, &c, &d); err != nil {
				t.Fatal(err)
			}
			plan += d + "\n"
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		if !strings.Contains(plan, tc.index) || strings.Contains(plan, "TEMP B-TREE") {
			t.Fatal(plan)
		}
	}
}

type countedQueries struct {
	db               *sql.DB
	queries, singles int
}

func (c *countedQueries) Query(q string, a ...any) (*sql.Rows, error) {
	c.queries++
	return c.db.Query(q, a...)
}
func (c *countedQueries) QueryRow(q string, a ...any) *sql.Row {
	c.singles++
	return c.db.QueryRow(q, a...)
}
func TestAccountNamesAreReadInOneStatement(t *testing.T) {
	s, _ := testStore(t)
	r := sample("label-query", "synthetic-client", "codex")
	ingest(t, s, r)
	if err := s.SyncAccounts([]AccountInput{{ID: r.AuthID, Provider: "codex", Label: "Account remark"}}); err != nil {
		t.Fatal(err)
	}
	counter := &countedQueries{db: s.reader}
	view := ReadView{db: counter}
	rows, err := view.Groups(window(t), "accounts")
	if err != nil || len(rows) != 1 || rows[0].Name != "Account remark" || counter.queries != 1 || counter.singles != 0 {
		t.Fatal(rows, err, counter)
	}
}
