package db

import (
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSQLiteJournalCompatibility(t *testing.T) {
	for _, mode := range []string{"delete", "wal"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "server.db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var version, actualMode string
			if err := db.QueryRow("SELECT sqlite_version()").Scan(&version); err != nil {
				t.Fatal(err)
			}
			var numeric int
			for _, part := range strings.Split(version, ".") {
				n, err := strconv.Atoi(part)
				if err != nil {
					t.Fatal(err)
				}
				numeric = numeric*1000 + n
			}
			if numeric < 3051003 {
				t.Fatalf("SQLite %s predates the WAL fix", version)
			}
			t.Log("embedded SQLite", version)
			if err := db.QueryRow("PRAGMA journal_mode=" + mode).Scan(&actualMode); err != nil || actualMode != mode {
				t.Fatalf("journal mode %s: %v", actualMode, err)
			}
			if _, err = db.Exec("CREATE TABLE device_test(id INTEGER PRIMARY KEY)"); err != nil {
				t.Fatal(err)
			}
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			if _, err = tx.Exec("INSERT INTO device_test VALUES(42)"); err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			var id int
			if err := reopened.QueryRow("SELECT id FROM device_test").Scan(&id); err != nil || id != 42 {
				t.Fatalf("reopened row %d: %v", id, err)
			}
		})
	}
}
