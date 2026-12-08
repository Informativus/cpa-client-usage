package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Opt-in: exercise a realistic history without making every CI unit run seed a million rows.
func TestLargeHistoryPerformance(t *testing.T) {
	raw := os.Getenv("CPA_USAGE_PERF_ROWS")
	if raw == "" {
		t.Skip("set CPA_USAGE_PERF_ROWS to run the large-history audit")
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1000 || n > 3000000 {
		t.Fatal("invalid CPA_USAGE_PERF_ROWS")
	}
	s, path := testStore(t)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < 100; i++ {
		if _, err = tx.Exec("INSERT INTO clients(id,name,masked,native,configured,first_seen,last_seen) VALUES(?,?,?,1,1,0,0)", fmt.Sprintf("c%d", i), fmt.Sprintf("Client %d", i), "synthetic-masked"); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec("INSERT INTO accounts(id,name) VALUES(?,?)", fmt.Sprintf("a%d", i), fmt.Sprintf("Account %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.Exec(`WITH RECURSIVE seq(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM seq WHERE n+1<?)
 INSERT INTO events(id,trace_id,at,client_id,provider,executor,model,alias,response_model,account_id,auth_type,generate,stream,failed,status,latency_ms,ttft_ms,input,output,reasoning,cache_read,cache_write,total,missing_usage,cache_read_reported)
 SELECT printf('perf-%09d',n),'',1796083200000+((n*604799)/?)*1000,'c'||(n%100),'provider-'||(n%4),'synthetic','model-'||(n%80),'','','a'||(n%100),'synthetic',1,n%2,n%13=0,CASE WHEN n%13=0 THEN 429 ELSE 200 END,10+n%200,5+n%100,100,50,20,30,0,150,0,1 FROM seq`, n, n)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("ANALYZE"); err != nil {
		t.Fatal(err)
	}
	f := window(t)
	f.Limit = 30
	f.Kind = "all"
	metrics := map[string]any{"rows": n}
	measure := func(name string, fn func() error) {
		start := time.Now()
		if err := fn(); err != nil {
			t.Fatal(name, err)
		}
		metrics[name+"_ms"] = float64(time.Since(start).Microseconds()) / 1000
	}
	measure("summary", func() error {
		v, e := s.Summary(f)
		if e == nil && (v.Calls != int64(n) || v.Total != int64(n)*150) {
			return fmt.Errorf("wrong totals: %+v", v)
		}
		return e
	})
	measure("report", func() error {
		view, closeView, e := s.Snapshot()
		if e != nil {
			return e
		}
		defer closeView()
		if _, e = view.Summary(f); e != nil {
			return e
		}
		for _, d := range []string{"clients", "providers", "models", "accounts"} {
			if _, e = view.Groups(f, d); e != nil {
				return e
			}
		}
		_, e = view.Trend(f)
		return e
	})
	measure("events", func() error { _, _, e := s.Events(f); return e })
	f.Model = "model-17"
	measure("model_filter", func() error { _, e := s.Summary(f); return e })
	measure("model_events", func() error { _, _, e := s.Events(f); return e })
	f.Model = ""
	f.Client = "c17"
	measure("client_events", func() error { _, _, e := s.Events(f); return e })
	f.Client = ""
	measure("quality", func() error { _, e := s.Quality(f); return e })
	var wg sync.WaitGroup
	failures := make(chan error, 5)
	startConcurrent := time.Now()
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			view, done, e := s.Snapshot()
			if e != nil {
				failures <- e
				return
			}
			defer done()
			total, e := view.Summary(f)
			if e != nil {
				failures <- e
				return
			}
			groups, e := view.Groups(f, "providers")
			if e != nil {
				failures <- e
				return
			}
			var sum int64
			for _, g := range groups {
				sum += g.Calls
			}
			if sum != total.Calls {
				failures <- fmt.Errorf("concurrent snapshot mismatch %d != %d", sum, total.Calls)
			}
		}()
	}
	var writeTimes []float64
	for i := 0; i < 200; i++ {
		record := sample(fmt.Sprintf("perf-live-%d", i), "synthetic-concurrent-key", "codex")
		start := time.Now()
		if ok, e := s.Ingest(record); e != nil || !ok {
			t.Fatal(ok, e)
		}
		writeTimes = append(writeTimes, float64(time.Since(start).Microseconds())/1000)
	}
	wg.Wait()
	close(failures)
	for e := range failures {
		t.Fatal(e)
	}
	sort.Float64s(writeTimes)
	metrics["concurrent_four_reports_ms"] = float64(time.Since(startConcurrent).Microseconds()) / 1000
	metrics["concurrent_ingest_p95_ms"] = writeTimes[189]
	final, e := s.Summary(f)
	if e != nil || final.Calls != int64(n+200) || final.Total != int64(n+200)*150 {
		t.Fatal(final, e)
	}
	if stat, e := os.Stat(path); e == nil {
		metrics["legacy_database_bytes"] = stat.Size()
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var daily *Store
	zone, err := time.LoadLocation(f.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	measure("migration", func() error { var e error; daily, e = OpenDaily(path, zone); return e })
	defer daily.Close()
	for name, dbQuery := range map[string]string{"daily_rows": "SELECT COUNT(*) FROM daily_usage", "replay_fingerprints": "SELECT COUNT(*) FROM recent_executions"} {
		var value int64
		if err = daily.db.QueryRow(dbQuery).Scan(&value); err != nil {
			t.Fatal(err)
		}
		metrics[name] = value
	}
	if stat, e := os.Stat(path); e == nil {
		metrics["daily_database_bytes"] = stat.Size()
	}
	measure("daily_report", func() error {
		view, closeView, e := daily.Snapshot()
		if e != nil {
			return e
		}
		defer closeView()
		total, e := view.Summary(f)
		if e != nil {
			return e
		}
		if total.Calls != int64(n+200) || total.Total != int64(n+200)*150 {
			return fmt.Errorf("daily migration changed totals: %+v", total)
		}
		for _, dim := range []string{"clients", "providers", "models", "accounts"} {
			if _, e = view.Groups(f, dim); e != nil {
				return e
			}
		}
		_, e = view.Trend(f)
		return e
	})
	measure("daily_page", func() error { _, _, e := daily.DailyRows(f); return e })
	b, _ := json.Marshal(metrics)
	t.Log("PERFORMANCE " + string(b))
}
