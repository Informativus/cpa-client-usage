package usage

import (
	"net/url"
	"testing"
	"time"
)

func TestHourlyTrendAcrossPartialHourDST(t *testing.T) {
	for _, tc := range []struct {
		name, start, end, event string
	}{
		{"after fall transition", "2025-04-06T01:40:00+10:30", "2025-04-06T01:50:00+10:30", "2025-04-06T01:45:00+10:30"},
		{"across fall transition", "2025-04-06T01:40:00+11:00", "2025-04-06T01:50:00+10:30", "2025-04-06T01:45:00+10:30"},
		{"across spring transition", "2025-10-05T01:45:00+10:30", "2025-10-05T02:40:00+11:00", "2025-10-05T02:35:00+11:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := testStore(t)
			r := sample("edge", "synthetic-trend-client", "gemini")
			var err error
			r.RequestedAt, err = time.Parse(time.RFC3339, tc.event)
			if err != nil {
				t.Fatal(err)
			}
			ingest(t, s, r)
			f, err := ParseFilter(url.Values{"start": {tc.start}, "end": {tc.end}, "bucket": {"hour"}}, time.Now(), "Australia/Lord_Howe")
			if err != nil {
				t.Fatal(err)
			}
			buckets, err := s.Trend(f)
			if err != nil {
				t.Fatal(err)
			}
			var calls, total int64
			for _, b := range buckets {
				calls += b.Calls
				total += b.Total
			}
			if calls != 1 || total != 150 {
				t.Fatalf("trend lost stored usage: calls=%d total=%d buckets=%+v", calls, total, buckets)
			}
		})
	}
}
