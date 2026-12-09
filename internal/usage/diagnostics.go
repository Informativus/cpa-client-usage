package usage

import (
	"database/sql"
	"errors"
)

const failureBucketSQL = `CASE
	WHEN e.status=429 THEN '429'
	WHEN e.status BETWEEN 500 AND 599 THEN '5xx'
	WHEN e.status BETWEEN 400 AND 499 THEN 'other_4xx'
	WHEN e.status BETWEEN 100 AND 599 THEN 'other_http'
	ELSE 'unknown'
END`

func validFailureBucket(value string) bool {
	switch value {
	case "", "429", "5xx", "other_4xx", "other_http", "unknown":
		return true
	default:
		return false
	}
}

type Percentile struct {
	Samples int64    `json:"samples"`
	P95MS   *float64 `json:"p95_ms"`
}

type FailureGroup struct {
	Bucket string `json:"bucket"`
	Calls  int64  `json:"calls"`
}

type Quality struct {
	Latency  Percentile     `json:"latency"`
	TTFT     Percentile     `json:"ttft"`
	Failures []FailureGroup `json:"failures"`
}

func (s *ReadView) percentile(filter Filter, streamOnly bool) (Percentile, error) {
	clause, args := where(filter)
	metric := "e.latency_ms"
	condition := " AND e.latency_ms>0"
	if streamOnly {
		metric = "e.ttft_ms"
		condition = " AND e.stream=1 AND e.ttft_ms>0"
	}
	// Nearest rank from the upper tail: n-ceil(.95*n)=floor(n/20).
	// Keeping only the top five percent avoids ranking/materializing every row.
	statement := `WITH sample_count AS (
  SELECT COUNT(*) AS n FROM events e` + clause + condition + `
 )
 SELECT ` + metric + `,(SELECT n FROM sample_count)
 FROM events e` + clause + condition + `
 ORDER BY ` + metric + ` DESC LIMIT 1 OFFSET (SELECT n/20 FROM sample_count)`
	args = append(append([]any{}, args...), args...)
	var result Percentile
	err := s.db.QueryRow(statement, args...).Scan(&result.P95MS, &result.Samples)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return result, err
}

func (s *ReadView) Quality(filter Filter) (Quality, error) {
	quality := Quality{Failures: []FailureGroup{}}
	var err error
	if !s.daily {
		if quality.Latency, err = s.percentile(filter, false); err != nil {
			return quality, err
		}
		if quality.TTFT, err = s.percentile(filter, true); err != nil {
			return quality, err
		}
	}
	clause, args := where(filter)
	calls := "COUNT(*)"
	if s.daily {
		calls = "SUM(e.calls)"
	}
	rows, err := s.db.Query("SELECT "+failureBucketSQL+" AS bucket,"+calls+" AS calls FROM "+s.source()+clause+" AND e.failed=1 GROUP BY bucket ORDER BY calls DESC,bucket", args...)
	if err != nil {
		return quality, err
	}
	defer rows.Close()
	for rows.Next() {
		var group FailureGroup
		if err = rows.Scan(&group.Bucket, &group.Calls); err != nil {
			return quality, err
		}
		quality.Failures = append(quality.Failures, group)
	}
	return quality, rows.Err()
}

type ModelUsage struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Calls    int64  `json:"calls"`
	Total    int64  `json:"total"`
}

func (s *ReadView) TopClientModels(filter Filter) ([]ModelUsage, error) {
	if filter.Client == "" {
		return nil, errors.New("client filter required")
	}
	clause, args := where(filter)
	calls := "COUNT(*)"
	if s.daily {
		calls = "SUM(e.calls)"
	}
	rows, err := s.db.Query("SELECT e.provider,e.model,"+calls+" AS calls,"+scaledToken("total")+" AS scaled_total FROM "+s.source()+divisorJoin+clause+
		" GROUP BY e.provider,e.model ORDER BY scaled_total DESC,calls DESC,e.provider,e.model LIMIT 5", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	models := []ModelUsage{}
	for rows.Next() {
		var model ModelUsage
		if err = rows.Scan(&model.Provider, &model.Model, &model.Calls, &model.Total); err != nil {
			return nil, err
		}
		models = append(models, model)
	}
	return models, rows.Err()
}
