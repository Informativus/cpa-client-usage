package usage

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Record mirrors the additive CPA native usage contract; unknown fields are ignored.
// It deliberately excludes bodies, response headers, session IDs and auth secrets.
type Record struct {
	RequestID, TraceID, SelectionID                     string
	Provider, ExecutorType, Model, Alias, ResponseModel string
	APIKey, AccessProvider                              string
	IsNativeKey                                         bool
	AuthID, AuthIndex, AuthType                         string
	Generate                                            *bool
	Stream                                              bool
	RequestedAt                                         time.Time
	Latency, TTFT                                       time.Duration
	Failed                                              bool
	Failure                                             struct{ StatusCode int }
	Detail                                              Detail
}

type Detail struct {
	InputTokens     int64
	OutputTokens    int64
	ReasoningTokens int64
	CachedTokens    int64
	// Nil denotes an absent legacy field; an explicit zero must be preserved.
	CacheReadTokens     *int64
	CacheCreationTokens int64
	TotalTokens         int64
}

type AccountInput struct {
	ID        string `json:"id"`
	AuthIndex string `json:"auth_index"`
	Provider  string `json:"provider"`
	Type      string `json:"type"`
	Label     string `json:"label"`
	Email     string `json:"email"`
}

type Filter struct {
	Start, End                                     time.Time
	Timezone                                       string
	Client, Provider, Model, Account, Status, Kind string
	FailureBucket                                  string
	Limit, Offset                                  int
	Bucket                                         string
}

func ParseFilter(q url.Values, now time.Time, timezone string) (Filter, error) {
	f := Filter{Timezone: timezone, Client: q.Get("client"), Provider: q.Get("provider"), Model: q.Get("model"), Account: q.Get("account"), Status: q.Get("status"), Kind: q.Get("kind"), Limit: 50, Bucket: "day"}
	if f.Kind == "" {
		f.Kind = "generate"
	}
	if v := q.Get("timezone"); v != "" {
		f.Timezone = v
	}
	loc, err := time.LoadLocation(f.Timezone)
	if err != nil {
		return f, errors.New("invalid timezone")
	}
	t := now.In(loc)
	f.Start = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -6)
	f.End = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	for _, bound := range []struct {
		name   string
		target *time.Time
		end    bool
	}{{"start", &f.Start, false}, {"end", &f.End, true}} {
		v := q.Get(bound.name)
		if v == "" {
			continue
		}
		if len(v) == 10 {
			parsed, e := time.ParseInLocation("2006-01-02", v, loc)
			if e != nil {
				return f, errors.New("invalid date")
			}
			if bound.end {
				parsed = parsed.AddDate(0, 0, 1)
			}
			*bound.target = parsed
		} else {
			parsed, e := time.Parse(time.RFC3339, v)
			if e != nil {
				return f, errors.New("invalid date")
			}
			*bound.target = parsed
		}
	}
	if !f.End.After(f.Start) || f.End.After(f.Start.In(loc).AddDate(0, 0, 366)) {
		return f, errors.New("date range must be positive and at most 366 days")
	}
	for _, p := range []struct {
		name   string
		target *int
		max    int
	}{{"limit", &f.Limit, 500}, {"offset", &f.Offset, 1000000}} {
		if v := q.Get(p.name); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 0 || n > p.max || p.name == "limit" && n == 0 {
				return f, errors.New("invalid pagination")
			}
			*p.target = n
		}
	}
	if v := q.Get("bucket"); v != "" {
		f.Bucket = v
	}
	if f.Bucket != "day" && f.Bucket != "hour" {
		return f, errors.New("invalid bucket")
	}
	if f.Status != "" && f.Status != "success" && f.Status != "failed" {
		return f, errors.New("invalid status")
	}
	f.FailureBucket = q.Get("failure_bucket")
	if !validFailureBucket(f.FailureBucket) || f.FailureBucket != "" && f.Status == "success" {
		return f, errors.New("invalid failure bucket")
	}
	if f.Kind != "all" && f.Kind != "generate" && f.Kind != "count" {
		return f, errors.New("invalid kind")
	}
	return f, nil
}

type Totals struct {
	Calls              int64    `json:"calls"`
	Failures           int64    `json:"failures"`
	Input              int64    `json:"input"`
	Output             int64    `json:"output"`
	Reasoning          int64    `json:"reasoning"`
	CacheRead          int64    `json:"cache_read"`
	CacheWrite         int64    `json:"cache_write"`
	Total              int64    `json:"total"`
	MissingUsage       int64    `json:"missing_usage"`
	IncompleteUsage    int64    `json:"incomplete_usage"`
	UncertainCacheRead int64    `json:"uncertain_cache_read"`
	AvgLatency         *float64 `json:"avg_latency_ms"`
	AvgTTFT            *float64 `json:"avg_ttft_ms"`
}

type Group struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Masked     string `json:"masked,omitempty"`
	Native     bool   `json:"native"`
	Configured bool   `json:"configured"`
	LastUsed   string `json:"last_used,omitempty"`
	Totals
}

type Event struct {
	ID                                                     string  `json:"id"`
	Time                                                   string  `json:"time"`
	ClientID                                               string  `json:"client_id"`
	Client                                                 string  `json:"client"`
	Masked                                                 string  `json:"masked"`
	Provider                                               string  `json:"provider"`
	Model                                                  string  `json:"model"`
	Alias                                                  string  `json:"alias"`
	ResponseModel                                          string  `json:"response_model"`
	Account                                                string  `json:"account"`
	Failed                                                 bool    `json:"failed"`
	Status                                                 int     `json:"status"`
	Generate                                               bool    `json:"generate"`
	Stream                                                 bool    `json:"stream"`
	Latency                                                float64 `json:"latency_ms"`
	TTFT                                                   float64 `json:"ttft_ms"`
	Input, Output, Reasoning, CacheRead, CacheWrite, Total int64
	MissingUsage                                           bool `json:"missing_usage"`
	IncompleteUsage                                        bool `json:"incomplete_usage"`
	UncertainCacheRead                                     bool `json:"uncertain_cache_read"`
}

func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	r := []rune(s)
	if len(r) > max {
		s = string(r[:max])
	}
	return s
}

// ParseDailyFilter accepts calendar dates in the database's reporting zone.
func ParseDailyFilter(q url.Values, now time.Time, zone string) (Filter, error) {
	for _, name := range []string{"start", "end"} {
		if value := q.Get(name); value != "" && len(value) != len("2006-01-02") {
			return Filter{}, errors.New("daily statistics require calendar dates (YYYY-MM-DD)")
		}
	}
	if requested := q.Get("timezone"); requested != "" && requested != zone {
		return Filter{}, errors.New("daily statistics use the database timezone")
	}
	filter, err := ParseFilter(q, now, zone)
	filter.Bucket = "day"
	if err == nil {
		loc, loadErr := time.LoadLocation(zone)
		if loadErr != nil {
			return Filter{}, loadErr
		}
		for _, bound := range []struct {
			name   string
			target *time.Time
			offset int
		}{
			{"start", &filter.Start, 0}, {"end", &filter.End, 1},
		} {
			if text := q.Get(bound.name); text != "" {
				parsed, dateErr := time.Parse("2006-01-02", text)
				if dateErr != nil {
					return Filter{}, dateErr
				}
				noon := time.Date(parsed.Year(), parsed.Month(), parsed.Day()+bound.offset, 12, 0, 0, 0, loc)
				*bound.target = dayStart(noon, loc)
			}
		}
	}
	return filter, err
}
