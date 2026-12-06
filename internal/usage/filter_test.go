package usage

import (
	"net/url"
	"testing"
	"time"
)

func TestDateRangeCalendarDayLimit(t *testing.T) {
	for _, test := range []struct {
		name, timezone, start, end string
		wantError                  bool
	}{
		{"leap year 366 days", "Asia/Shanghai", "2024-01-01", "2024-12-31", false},
		{"leap year 367 days", "Asia/Shanghai", "2024-01-01", "2025-01-01", true},
		{"fall DST 366 days", "America/New_York", "2024-11-03", "2025-11-03", false},
		{"fall DST 367 days", "America/New_York", "2024-11-03", "2025-11-04", true},
		{"spring DST 366 days", "America/New_York", "2025-03-09", "2026-03-09", false},
		{"timestamp 366 days", "UTC", "2026-01-01T00:00:00Z", "2027-01-02T00:00:00Z", false},
		{"timestamp beyond limit", "UTC", "2026-01-01T00:00:00Z", "2027-01-02T01:00:00Z", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseFilter(url.Values{"start": {test.start}, "end": {test.end}}, time.Now(), test.timezone)
			if (err != nil) != test.wantError {
				t.Fatalf("ParseFilter(%s, %s, %s) error = %v, want error %v", test.start, test.end, test.timezone, err, test.wantError)
			}
		})
	}
}
