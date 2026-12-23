package usage

import (
	"database/sql"
	"math"
	"net/http"
	"strconv"
	"time"
)

// Hourly snapshots of the upstream limit windows reported with each response.
const quotaSchema = `CREATE TABLE IF NOT EXISTS quota_samples(
 at INTEGER NOT NULL, account_id TEXT NOT NULL, window_minutes INTEGER NOT NULL,
 used REAL NOT NULL, reset_at INTEGER NOT NULL,
 PRIMARY KEY(at,account_id,window_minutes)) WITHOUT ROWID`

// Reset times of one window differ by seconds between responses.
const quotaResetSlack = int64(time.Hour / time.Millisecond)

type quotaWindow struct {
	minutes, resetAt int64
	used             float64
}

// quotaWindows reads only the documented Codex limit headers; others are ignored.
func quotaWindows(h http.Header, now time.Time) []quotaWindow {
	var out []quotaWindow
	for _, name := range []string{"Primary", "Secondary"} {
		prefix := "X-Codex-" + name + "-"
		used, err := strconv.ParseFloat(h.Get(prefix+"Used-Percent"), 64)
		if err != nil || math.IsNaN(used) || used < 0 || used > 100 {
			continue
		}
		minutes, err := strconv.ParseInt(h.Get(prefix+"Window-Minutes"), 10, 64)
		if err != nil || minutes <= 0 || minutes > 366*24*60 {
			continue
		}
		// Prefer the absolute time: headers of a long connection may be hours old.
		reset, err := strconv.ParseInt(h.Get(prefix+"Reset-At"), 10, 64)
		if err != nil || reset <= 0 {
			after, e := strconv.ParseInt(h.Get(prefix+"Reset-After-Seconds"), 10, 64)
			if e != nil || after <= 0 {
				continue
			}
			reset = now.Unix() + after
		}
		if reset <= now.Unix() || reset > now.Unix()+minutes*60+3600 {
			continue
		}
		out = append(out, quotaWindow{minutes, reset * 1000, used})
	}
	return out
}

func recordQuota(tx *sql.Tx, account string, h http.Header, now time.Time) error {
	for _, w := range quotaWindows(h, now) {
		// Usage only grows within a window, so a lower value is an older snapshot.
		if _, err := tx.Exec(`INSERT INTO quota_samples(at,account_id,window_minutes,used,reset_at) VALUES(?,?,?,?,?)
			ON CONFLICT DO UPDATE SET
			 used=CASE WHEN excluded.reset_at>reset_at+? THEN excluded.used ELSE MAX(used,excluded.used) END,
			 reset_at=MAX(reset_at,excluded.reset_at)
			WHERE excluded.reset_at>=reset_at-?`,
			now.UTC().Truncate(time.Hour).UnixMilli(), account, w.minutes, w.used, w.resetAt, quotaResetSlack, quotaResetSlack); err != nil {
			return err
		}
	}
	return nil
}

// QuotaInput is the last limit state CPA holds for one account. Exhausted accounts
// serve no requests, so their state cannot arrive with a usage record.
type QuotaInput struct {
	ID         string            `json:"id"`
	AuthIndex  string            `json:"auth_index"`
	Provider   string            `json:"provider"`
	ObservedAt time.Time         `json:"observed_at"`
	Signals    map[string]string `json:"signals"`
}

func (s *Store) SyncQuota(entries []QuotaInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.clock()
	for _, q := range entries {
		provider := clean(q.Provider, 120)
		if provider == "" || q.ID == "" && q.AuthIndex == "" || q.ObservedAt.IsZero() || q.ObservedAt.After(now.Add(time.Hour)) {
			continue
		}
		h := http.Header{}
		for name, value := range q.Signals {
			h.Set(name, value)
		}
		if len(quotaWindows(h, q.ObservedAt)) == 0 {
			continue
		}
		account, err := s.observeAccount(tx, provider, q.ID, q.AuthIndex)
		if err != nil {
			return err
		}
		if err = recordQuota(tx, account, h, q.ObservedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Consumption is the actual usage of one client, model or account on one day.
// Client divisors are not applied: upstream limits are spent by real tokens.
type Consumption struct {
	Day              string  `json:"day"`
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	CostUSD          float64 `json:"cost_usd"`
	UnknownCostCalls int64   `json:"unknown_cost_calls"`
	Calls            int64   `json:"calls"`
	Total            int64   `json:"total"`
	RateLimited      int64   `json:"rate_limited"`
}

type LimitClient struct {
	Name    string  `json:"name"`
	CostUSD float64 `json:"cost_usd"`
}

type LimitWindow struct {
	Account     string        `json:"account"`
	Minutes     int64         `json:"window_minutes"`
	Used        float64       `json:"used_percent"`
	ResetAt     string        `json:"reset_at"`
	ObservedAt  string        `json:"observed_at"`
	ExhaustedAt string        `json:"exhausted_at,omitempty"`
	CostUSD     float64       `json:"cost_usd"`
	Clients     []LimitClient `json:"clients"`
}

type Limits struct {
	Clients  []Consumption `json:"clients"`
	Models   []Consumption `json:"models"`
	Accounts []Consumption `json:"accounts"`
	Windows  []LimitWindow `json:"windows"`
}

const clientNameSQL = `COALESCE(NULLIF(c.name,''),c.masked)`

func (s *ReadView) consumption(f Filter, id, name, join string, zone *time.Location) ([]Consumption, error) {
	w, args := where(f)
	rows, err := s.db.Query(`SELECT e.at,`+id+`,`+name+`,SUM(e.calls),SUM(e.total),SUM(CASE WHEN e.status=429 THEN e.calls ELSE 0 END)`+
		costAggregate(true, false)+` FROM daily_usage e`+join+priceJoin+w+` GROUP BY 1,2 ORDER BY 1,2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Consumption{}
	for rows.Next() {
		var c Consumption
		var at int64
		var cost sql.NullFloat64
		if err = rows.Scan(&at, &c.ID, &c.Name, &c.Calls, &c.Total, &c.RateLimited, &cost, &c.UnknownCostCalls); err != nil {
			return nil, err
		}
		c.CostUSD = cost.Float64
		c.Day = time.UnixMilli(at).In(zone).Format("2006-01-02")
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *ReadView) Limits(f Filter, now time.Time) (Limits, error) {
	var l Limits
	zone, err := time.LoadLocation(f.Timezone)
	if err != nil {
		return l, err
	}
	if l.Clients, err = s.consumption(f, "e.client_id", clientNameSQL, " JOIN clients c ON c.id=e.client_id", zone); err != nil {
		return l, err
	}
	if l.Models, err = s.consumption(f, "e.model", "e.model", "", zone); err != nil {
		return l, err
	}
	if l.Accounts, err = s.consumption(f, "a.id", "a.name", accountJoin, zone); err != nil {
		return l, err
	}
	l.Windows, err = s.limitWindows(now, zone)
	return l, err
}

// limitWindows returns the open window of each account and who spent it. Usage is
// stored by day, so the first day of a window is counted from its midnight.
func (s *ReadView) limitWindows(now time.Time, zone *time.Location) ([]LimitWindow, error) {
	rows, err := s.db.Query(`WITH q AS (
		SELECT a.id,a.name,e.window_minutes AS minutes,e.at,e.used,e.reset_at,
		 MAX(e.reset_at) OVER (PARTITION BY a.id,e.window_minutes) AS latest
		FROM quota_samples e`+accountJoin+` WHERE e.reset_at>?)
		SELECT id,name,minutes,MAX(used),latest,MAX(at),MIN(CASE WHEN used>=100 THEN at END)
		FROM q WHERE reset_at>=latest-? GROUP BY id,minutes ORDER BY MAX(used) DESC,name`, now.UnixMilli(), quotaResetSlack)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, ids, starts := []LimitWindow{}, []string{}, []int64{}
	for rows.Next() {
		var w LimitWindow
		var id string
		var reset, observed int64
		var exhausted sql.NullInt64
		if err = rows.Scan(&id, &w.Account, &w.Minutes, &w.Used, &reset, &observed, &exhausted); err != nil {
			return nil, err
		}
		stamp := func(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }
		w.ResetAt, w.ObservedAt, w.Clients = stamp(reset), stamp(observed), []LimitClient{}
		if exhausted.Valid {
			w.ExhaustedAt = stamp(exhausted.Int64)
		}
		out, ids = append(out, w), append(ids, id)
		starts = append(starts, dayStart(time.UnixMilli(reset).Add(-time.Duration(w.Minutes)*time.Minute), zone).UnixMilli())
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if out[i].Minutes < 24*60 {
			continue // Daily rows cannot attribute a window shorter than a day.
		}
		if err = s.windowClients(&out[i], ids[i], starts[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *ReadView) windowClients(w *LimitWindow, account string, start int64) error {
	rows, err := s.db.Query(`SELECT `+clientNameSQL+costAggregate(true, false)+` AS unknown FROM daily_usage e
		JOIN clients c ON c.id=e.client_id`+priceJoin+` WHERE e.at>=? AND `+accountFilter+`
		GROUP BY e.client_id ORDER BY 2 DESC`, start, account)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c LimitClient
		var cost sql.NullFloat64
		var unknown int64
		if err = rows.Scan(&c.Name, &cost, &unknown); err != nil {
			return err
		}
		c.CostUSD = cost.Float64
		w.CostUSD += c.CostUSD
		if c.CostUSD > 0 && len(w.Clients) < 3 {
			w.Clients = append(w.Clients, c)
		}
	}
	return rows.Err()
}
