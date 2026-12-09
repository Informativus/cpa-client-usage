package usage

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"
)

const replayWindow = 24 * time.Hour

const dailySchema = `
CREATE TABLE daily_usage(
 at INTEGER NOT NULL, client_id TEXT NOT NULL, provider TEXT NOT NULL, model TEXT NOT NULL,
 account_id TEXT NOT NULL, generate INTEGER NOT NULL, failed INTEGER NOT NULL, status INTEGER NOT NULL,
 last_at INTEGER NOT NULL, calls INTEGER NOT NULL, input INTEGER NOT NULL, output INTEGER NOT NULL,
 reasoning INTEGER NOT NULL, cache_read INTEGER NOT NULL, cache_write INTEGER NOT NULL, total INTEGER NOT NULL,
 missing_usage INTEGER NOT NULL,incomplete INTEGER NOT NULL,uncertain INTEGER NOT NULL,
 latency_sum REAL NOT NULL,latency_n INTEGER NOT NULL,ttft_sum REAL NOT NULL,ttft_n INTEGER NOT NULL,
 PRIMARY KEY(at,client_id,provider,model,account_id,generate,failed,status)
) WITHOUT ROWID;
CREATE INDEX daily_client_at ON daily_usage(client_id,at);
CREATE INDEX daily_provider_at ON daily_usage(provider,at);
CREATE INDEX daily_model_at ON daily_usage(model,at);
CREATE INDEX daily_account_at ON daily_usage(account_id,at);
CREATE TABLE recent_executions(id BLOB PRIMARY KEY, at INTEGER NOT NULL) WITHOUT ROWID;
CREATE INDEX recent_executions_at ON recent_executions(at);
`

const dailyColumns = `at,client_id,provider,model,account_id,generate,failed,status,last_at,calls,input,output,
 reasoning,cache_read,cache_write,total,missing_usage,incomplete,uncertain,latency_sum,latency_n,ttft_sum,ttft_n`

const dailyAggregate = `COALESCE(SUM(e.calls),0),COALESCE(SUM(e.failed*e.calls),0),COALESCE(SUM(e.input),0),
 COALESCE(SUM(e.output),0),COALESCE(SUM(e.reasoning),0),COALESCE(SUM(e.cache_read),0),
 COALESCE(SUM(e.cache_write),0),COALESCE(SUM(e.total),0),COALESCE(SUM(e.missing_usage),0),
 COALESCE(SUM(e.incomplete),0),COALESCE(SUM(e.uncertain),0),
 SUM(e.latency_sum)/NULLIF(SUM(e.latency_n),0),SUM(e.ttft_sum)/NULLIF(SUM(e.ttft_n),0)`

func dailyScaledAggregate() string {
	return `SUM(e.calls),SUM(e.failed*e.calls),` + scaledToken("input") + "," + scaledToken("output") + "," + scaledToken("reasoning") + "," + scaledToken("cache_read") + "," + scaledToken("cache_write") + "," + scaledToken("total") + `,SUM(e.missing_usage),SUM(e.incomplete),SUM(e.uncertain),SUM(e.latency_sum)/NULLIF(SUM(e.latency_n),0),SUM(e.ttft_sum)/NULLIF(SUM(e.ttft_n),0)`
}

const dailyUpsert = `INSERT INTO daily_usage(` + dailyColumns + `) VALUES(?,?,?,?,?,?,?,?,?,1,?,?,?,?,?,?,?,?,?,?,?,?,?)` + mergeDaily

const mergeDaily = ` ON CONFLICT DO UPDATE SET last_at=MAX(last_at,excluded.last_at),calls=calls+excluded.calls,input=input+excluded.input,
 output=output+excluded.output,reasoning=reasoning+excluded.reasoning,cache_read=cache_read+excluded.cache_read,
 cache_write=cache_write+excluded.cache_write,total=total+excluded.total,missing_usage=missing_usage+excluded.missing_usage,
 incomplete=incomplete+excluded.incomplete,uncertain=uncertain+excluded.uncertain,latency_sum=latency_sum+excluded.latency_sum,
 latency_n=latency_n+excluded.latency_n,ttft_sum=ttft_sum+excluded.ttft_sum,ttft_n=ttft_n+excluded.ttft_n`

// Normalize HTTP codes to the existing failure categories, so distinct codes do
// not create one stored bucket each. The value is never shown as an exact status.
func statusClass(failed bool, code int) int {
	switch {
	case !failed:
		return 0
	case code == 429:
		return 429
	case code >= 500 && code <= 599:
		return 500
	case code >= 400 && code <= 499:
		return 400
	case code >= 100 && code <= 599:
		return 200
	default:
		return 0
	}
}

func dayStart(at time.Time, zone *time.Location) time.Time {
	local := at.In(zone)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	if midnight.Day() != local.Day() {
		// When midnight is skipped, Go may return a time on the previous date.
		// The offset transition is the first actual instant on the new date.
		_, next := midnight.ZoneBounds()
		if !next.IsZero() && next.In(zone).Day() == local.Day() {
			return next.In(zone)
		}
	}
	return midnight
}

// Use the civil date fields before converting to local midnight. In zones
// with a midnight clock change, adding 24 hours or normalizing midnight first
// can select the previous calendar day.
func calendarDayOffset(date time.Time, days int, zone *time.Location) time.Time {
	noon := time.Date(date.Year(), date.Month(), date.Day()+days, 12, 0, 0, 0, zone)
	return dayStart(noon, zone)
}

func executionFingerprint(id string) []byte {
	hash := sha256.Sum256([]byte(id))
	return hash[:16]
}

func (s *Store) migrateDaily(zone *time.Location) (bool, error) {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return false, err
	}
	if version > 3 {
		return false, errors.New("database created by a newer plugin version")
	}
	if version == 3 {
		var zoneName string
		if err := s.db.QueryRow("SELECT value FROM metadata WHERE key='rollup_timezone'").Scan(&zoneName); err != nil {
			return false, err
		}
		stored, err := time.LoadLocation(zoneName)
		if err != nil {
			return false, err
		}
		s.dailyZone = stored
		if err = s.db.QueryRow("SELECT value FROM metadata WHERE key='identity_secret'").Scan(&s.secret); err != nil {
			return false, err
		}
		if len(s.secret) != 32 {
			return false, errors.New("invalid database identity secret")
		}
		var cutoff int64
		if err = s.db.QueryRow("SELECT value FROM metadata WHERE key='cleared_before'").Scan(&cutoff); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		s.clearedBefore.Store(cutoff)
		if err = s.db.QueryRow("SELECT value FROM metadata WHERE key='replay_floor'").Scan(&s.replayFloor); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		return false, nil
	}
	if err := s.migrate(); err != nil {
		return false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(dailySchema); err != nil {
		return false, err
	}
	var first, latest sql.NullInt64
	if err = tx.QueryRow("SELECT (SELECT MIN(at) FROM events),(SELECT MAX(at) FROM events)").Scan(&first, &latest); err != nil {
		return false, err
	}
	if first.Valid {
		const migrateDay = `INSERT INTO daily_usage(` + dailyColumns + `)
   SELECT ?,e.client_id,e.provider,e.model,e.account_id,e.generate,e.failed,
   CASE WHEN e.failed=0 THEN 0 WHEN e.status=429 THEN 429 WHEN e.status BETWEEN 500 AND 599 THEN 500
   WHEN e.status BETWEEN 400 AND 499 THEN 400 WHEN e.status BETWEEN 100 AND 599 THEN 200 ELSE 0 END AS class,
   MAX(e.at),COUNT(*),SUM(e.input),SUM(e.output),SUM(e.reasoning),SUM(e.cache_read),SUM(e.cache_write),
   SUM(e.total),SUM(e.missing_usage),SUM(` + incompleteUsageSQL + `),SUM(` + uncertainCacheReadSQL + `),
   SUM(CASE WHEN e.latency_ms>0 THEN e.latency_ms ELSE 0 END),SUM(e.latency_ms>0),
   SUM(CASE WHEN e.stream=1 AND e.ttft_ms>0 THEN e.ttft_ms ELSE 0 END),SUM(e.stream=1 AND e.ttft_ms>0)
   FROM events e WHERE e.at>=? AND e.at<? GROUP BY e.client_id,e.provider,e.model,e.account_id,e.generate,e.failed,class` + mergeDaily
		// Each interval is within one local date and a single UTC offset.
		// Some zones repeat midnight or briefly return to the previous date.
		// Merge both pieces into the same bucket as live ingestion.
		for start := time.UnixMilli(first.Int64).In(zone); start.UnixMilli() <= latest.Int64; {
			_, offset := start.Zone()
			next := time.Date(start.Year(), start.Month(), start.Day()+1, 0, 0, 0, 0, time.UTC).Add(-time.Duration(offset) * time.Second).In(zone)
			_, transition := start.ZoneBounds()
			if transition.After(start) && transition.Before(next) {
				next = transition
			}
			if !next.After(start) {
				return false, errors.New("could not advance daily history migration")
			}
			if _, err = tx.Exec(migrateDay, dayStart(start, zone).UnixMilli(), start.UnixMilli(), next.UnixMilli()); err != nil {
				return false, err
			}
			start = next
		}
		var before, after [11]int64
		targets := func(values *[11]int64) []any {
			output := make([]any, len(values))
			for i := range values {
				output[i] = &values[i]
			}
			return output
		}
		const previous = `SELECT COUNT(*),SUM(e.failed),SUM(e.input),SUM(e.output),SUM(e.reasoning),SUM(e.cache_read),
          SUM(e.cache_write),SUM(e.total),SUM(e.missing_usage),SUM(` + incompleteUsageSQL + `),SUM(` + uncertainCacheReadSQL + `) FROM events e`
		const converted = `SELECT SUM(calls),SUM(failed*calls),SUM(input),SUM(output),SUM(reasoning),SUM(cache_read),
          SUM(cache_write),SUM(total),SUM(missing_usage),SUM(incomplete),SUM(uncertain) FROM daily_usage`
		if err = tx.QueryRow(previous).Scan(targets(&before)...); err != nil {
			return false, err
		}
		if err = tx.QueryRow(converted).Scan(targets(&after)...); err != nil {
			return false, err
		}
		if before != after {
			return false, errors.New("daily history migration totals mismatch")
		}
		s.replayFloor = time.UnixMilli(latest.Int64).Add(-replayWindow).UnixMilli()
		rows, err := tx.Query("SELECT id,at FROM events WHERE at>=?", s.replayFloor)
		if err != nil {
			return false, err
		}
		for rows.Next() {
			var id string
			var at int64
			if err = rows.Scan(&id, &at); err != nil {
				rows.Close()
				return false, err
			}
			if _, err = tx.Exec("INSERT INTO recent_executions(id,at) VALUES(?,?)", executionFingerprint(id), at); err != nil {
				rows.Close()
				return false, err
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return false, err
		}
	}
	if _, err = tx.Exec("INSERT INTO metadata(key,value) VALUES('rollup_timezone',?),('replay_floor',?)", zone.String(), s.replayFloor); err != nil {
		return false, err
	}
	if _, err = tx.Exec("DROP TABLE events; PRAGMA user_version=3"); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	s.dailyZone = zone
	return first.Valid, nil
}

// Advancing in hourly steps keeps the replay table bounded without a delete scan per call.
func (s *Store) advanceReplayWindow(tx *sql.Tx, at time.Time) (int64, error) {
	next := at.UTC().Truncate(time.Hour).Add(-replayWindow).UnixMilli()
	if next <= s.replayFloor {
		return s.replayFloor, nil
	}
	if _, err := tx.Exec("DELETE FROM recent_executions WHERE at<?", next); err != nil {
		return s.replayFloor, err
	}
	_, err := tx.Exec("UPDATE metadata SET value=? WHERE key='replay_floor'", next)
	return next, err
}

// DailyRow is a grouped statistics row. It never contains an execution identifier.
type DailyRow struct {
	Day      string `json:"day"`
	Client   string `json:"client"`
	Masked   string `json:"masked"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Account  string `json:"account"`
	Totals
}

func (s *ReadView) DailyRows(f Filter) ([]DailyRow, int64, error) {
	w, args := where(f)
	const group = " GROUP BY e.at,e.client_id,e.provider,e.model,a.id"
	var total int64
	if err := s.db.QueryRow("SELECT COUNT(*) FROM (SELECT 1 FROM daily_usage e"+accountJoin+w+group+")", args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.db.Query(`SELECT e.at,COALESCE(NULLIF(c.name,''),'未命名 Key'),c.masked,e.provider,e.model,a.name,`+
		dailyScaledAggregate()+costAggregate(true, true)+` FROM daily_usage e JOIN clients c ON c.id=e.client_id`+accountJoin+priceJoin+divisorJoin+w+group+
		" ORDER BY e.at DESC,e.client_id,e.provider,e.model,a.id LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	zone, err := time.LoadLocation(f.Timezone)
	if err != nil {
		return nil, 0, err
	}
	items := []DailyRow{}
	for rows.Next() {
		var item DailyRow
		var at int64
		targets := []any{&at, &item.Client, &item.Masked, &item.Provider, &item.Model, &item.Account}
		if err = rows.Scan(append(targets, totalsTargets(&item.Totals)...)...); err != nil {
			return nil, 0, err
		}
		item.Day = time.UnixMilli(at).In(zone).Format("2006-01-02")
		items = append(items, item)
	}
	return items, total, rows.Err()
}
