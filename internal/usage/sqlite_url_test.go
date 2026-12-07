package usage

import "testing"

func TestSQLiteFileURL(t *testing.T) {
	tests := map[string]string{
		"/var/data/usage #1.sqlite":   "file:///var/data/usage%20%231.sqlite",
		"C:/CPA Data/usage #1.sqlite": "file:///C:/CPA%20Data/usage%20%231.sqlite",
	}
	for path, want := range tests {
		u := sqliteFileURL(path)
		if got := u.String(); got != want {
			t.Errorf("SQLite URI for %q = %q, want %q", path, got, want)
		}
	}
}
