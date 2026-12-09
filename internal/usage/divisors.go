package usage

import (
	"errors"
	"math"
	"strings"
)

const divisorSchema = `CREATE TABLE IF NOT EXISTS client_divisors(client_id TEXT PRIMARY KEY, divisor REAL NOT NULL CHECK(divisor>0)) WITHOUT ROWID`
const divisorJoin = ` LEFT JOIN client_divisors dv ON dv.client_id=e.client_id `

var ErrInvalidDivisor = errors.New("invalid client divisor")

type ClientDivisor struct {
	ClientID string   `json:"client_id"`
	Divisor  *float64 `json:"divisor"`
}

func (s *Store) Divisors() ([]ClientDivisor, error) {
	rows, err := s.reader.Query(`SELECT client_id,divisor FROM client_divisors ORDER BY client_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClientDivisor{}
	for rows.Next() {
		var d ClientDivisor
		if err = rows.Scan(&d.ClientID, &d.Divisor); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) SetDivisor(d ClientDivisor) error {
	if v := d.Divisor; v != nil && (math.IsNaN(*v) || *v <= 0 || *v > 1000) {
		return ErrInvalidDivisor
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var known bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM clients WHERE id=?)`, d.ClientID).Scan(&known); err != nil {
		return err
	}
	if !known {
		return ErrInvalidDivisor
	}
	if d.Divisor == nil || *d.Divisor <= 1 {
		_, err = tx.Exec(`DELETE FROM client_divisors WHERE client_id=?`, d.ClientID)
	} else {
		_, err = tx.Exec(`INSERT INTO client_divisors(client_id,divisor) VALUES(?,?) ON CONFLICT(client_id) DO UPDATE SET divisor=excluded.divisor`, d.ClientID, *d.Divisor)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Avoid floating point conversion of unscaled integer counters (including values above 2^53).
func scaledToken(column string) string {
	raw := `COALESCE(SUM(e.` + column + `),0)`
	return `CASE WHEN dv.divisor IS NULL THEN ` + raw + ` ELSE CAST(ROUND(` + raw + `/dv.divisor) AS INTEGER) END`
}

// Each inner row has one client and one output bucket. Scale only its summed
// tokens and valid cost, retaining raw counts and weights for the outer sum.
func (s *ReadView) clientSubtotals(bucket, source, where string) string {
	calls, failed, incomplete, uncertain := `COUNT(*)`, `SUM(e.failed)`, `SUM(`+incompleteUsageSQL+`)`, `SUM(`+uncertainCacheReadSQL+`)`
	latency := `SUM(CASE WHEN e.latency_ms>0 THEN e.latency_ms END),COUNT(CASE WHEN e.latency_ms>0 THEN 1 END)`
	ttft := `SUM(CASE WHEN e.stream=1 AND e.ttft_ms>0 THEN e.ttft_ms END),COUNT(CASE WHEN e.stream=1 AND e.ttft_ms>0 THEN 1 END)`
	last := `e.at`
	if s.daily {
		calls, failed, incomplete, uncertain = `SUM(e.calls)`, `SUM(e.failed*e.calls)`, `SUM(e.incomplete)`, `SUM(e.uncertain)`
		latency = `SUM(e.latency_sum),SUM(e.latency_n)`
		ttft = `SUM(e.ttft_sum),SUM(e.ttft_n)`
		last = `e.last_at`
	}
	columns := []string{bucket, `MAX(` + last + `)`, calls, failed}
	for _, col := range []string{"input", "output", "reasoning", "cache_read", "cache_write", "total"} {
		columns = append(columns, scaledToken(col))
	}
	columns = append(columns, `SUM(e.missing_usage)`, incomplete, uncertain, latency, ttft)
	return `WITH subtotals(bucket,last_at,calls,failures,input,output,reasoning,cache_read,cache_write,total,missing,incomplete,uncertain,latency_sum,latency_n,ttft_sum,ttft_n,cost,unknown_calls) AS (SELECT ` + strings.Join(columns, ",") + costAggregate(s.daily, true) + ` FROM ` + source + divisorJoin + where + ` GROUP BY e.client_id,1) `
}

const sumSubtotals = `COALESCE(SUM(calls),0),COALESCE(SUM(failures),0),COALESCE(SUM(input),0),COALESCE(SUM(output),0),COALESCE(SUM(reasoning),0),COALESCE(SUM(cache_read),0),COALESCE(SUM(cache_write),0),COALESCE(SUM(total),0),COALESCE(SUM(missing),0),COALESCE(SUM(incomplete),0),COALESCE(SUM(uncertain),0),1.0*SUM(latency_sum)/NULLIF(SUM(latency_n),0),1.0*SUM(ttft_sum)/NULLIF(SUM(ttft_n),0),SUM(cost),COALESCE(SUM(unknown_calls),0)`

func (s *ReadView) hasDivisors() (bool, error) {
	var any bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM client_divisors)`).Scan(&any)
	return any, err
}
