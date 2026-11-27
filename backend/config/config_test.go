package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestPrivateConfigInitialization(t *testing.T) {
	file := filepath.Join(t.TempDir(), "server.yaml")
	var workers sync.WaitGroup
	keys := make(chan string, 8)
	for i := 0; i < cap(keys); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			cfg, err := loadConfig(file)
			if err != nil {
				t.Error(err)
				return
			}
			if cfg.Db.ShowSql {
				t.Error("default SQL logging enabled")
			}
			keys <- cfg.SignKey
		}()
	}
	workers.Wait()
	close(keys)
	var key string
	for k := range keys {
		if k == "" || key != "" && key != k {
			t.Fatal("inconsistent signing key")
		}
		key = k
	}
	st, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0600 {
		t.Fatalf("mode = %v", st.Mode())
	}
	if err = os.Chmod(file, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err = loadConfig(file); err != nil {
		t.Fatal(err)
	}
	st, _ = os.Stat(file)
	if st.Mode().Perm() != 0400 {
		t.Fatal("existing permissions changed")
	}
}
func TestInvalidConfigIsPreserved(t *testing.T) {
	file := filepath.Join(t.TempDir(), "server.yaml")
	const broken = "db: [invalid"
	if err := os.WriteFile(file, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(file); err == nil {
		t.Fatal("malformed file accepted")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != broken {
		t.Fatal("invalid file changed", err)
	}
	if _, err := loadConfig(t.TempDir()); err == nil {
		t.Fatal("read failure ignored")
	}
}
