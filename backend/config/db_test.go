package config

import "testing"

func TestSQLiteBusyTimeout(t *testing.T) {
	for _, tc := range []struct{ driver, dsn, want string }{
		{"sqlite", "file:books", "file:books?_pragma=busy_timeout(5000)"},
		{"sqlite", "file:books?mode=rw", "file:books?mode=rw&_pragma=busy_timeout(5000)"},
		{"sqlite", "file:books?_pragma=busy_timeout%3D100", "file:books?_pragma=busy_timeout%3D100"},
		{"mysql", "db", "db"},
	} {
		cfg := DbConfig{Driver: tc.driver, Dsn: tc.dsn}
		if got := cfg.ConnectionString(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
