package rustdesk

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type daemonFixture struct {
	manager   daemonManager
	processes map[int]*daemonHandle
	starts    int
	signals   []int
	failStart int
}

func daemonTest(t *testing.T) *daemonFixture {
	dir := t.TempDir()
	f := &daemonFixture{processes: make(map[int]*daemonHandle)}
	f.manager = daemonManager{dir: dir, save: saveDaemons, open: func(pid int) (*daemonHandle, error) {
		if h := f.processes[pid]; h != nil {
			return h, nil
		}
		return nil, os.ErrNotExist
	}, start: func(exe, dir string) (*daemonHandle, error) {
		f.starts++
		if f.starts == f.failStart {
			return nil, errors.New("startup failed")
		}
		id := f.starts + 100
		h := &daemonHandle{identity: identity{id, fmt.Sprint(id)}, exe: exe, close: func() error { return nil }, kill: func() error { f.signals = append(f.signals, id); delete(f.processes, id); return nil }}
		f.processes[id] = h
		return h, nil
	}}
	relay, rendezvous, err := binaryPaths(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{relay, rendezvous} {
		if err := os.WriteFile(file, []byte("fake"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestDaemonTracking(t *testing.T) {
	f := daemonTest(t)
	for i := 0; i < 2; i++ {
		if running, err := f.manager.run("start"); err != nil || !running[0] || !running[1] {
			t.Fatal(running, err)
		}
	}
	if f.starts != 2 || len(f.signals) != 0 {
		t.Fatal("repeated start changed running processes")
	}
	if _, err := f.manager.run("stop"); err != nil {
		t.Fatal(err)
	}
	if len(f.signals) != 2 || len(f.processes) != 0 {
		t.Fatal("stop did not stop both tracked daemons")
	}
	if _, err := f.manager.run("stop"); err == nil {
		t.Fatal("acknowledged stop with no tracked daemons")
	}
}

func TestDaemonRollback(t *testing.T) {
	for _, stage := range []string{"first", "second", "persist"} {
		t.Run(stage, func(t *testing.T) {
			f := daemonTest(t)
			switch stage {
			case "first":
				f.failStart = 1
			case "second":
				f.failStart = 2
			case "persist":
				f.manager.save = func(string, []*identity) error { return errors.New("write failed") }
			}
			if _, err := f.manager.run("start"); err == nil {
				t.Fatal("expected failure")
			}
			if len(f.processes) != 0 {
				t.Fatal("startup left a live process")
			}
		})
	}
}

func TestDaemonIdentityPreflight(t *testing.T) {
	for _, condition := range []string{"missing", "malformed", "reused", "different executable", "legacy"} {
		t.Run(condition, func(t *testing.T) {
			f := daemonTest(t)
			if _, err := f.manager.run("start"); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(f.manager.dir, "daemons.json")
			switch condition {
			case "missing":
				delete(f.processes, 102)
			case "reused":
				f.processes[102].Birth = "new"
			case "different executable":
				f.processes[102].exe = f.processes[101].exe
			case "malformed":
				if err := os.WriteFile(file, []byte("[]"), 0600); err != nil {
					t.Fatal(err)
				}
			case "legacy":
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(f.manager.dir, "hbbr.pid"), []byte("101"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := f.manager.run("stop"); err == nil {
				t.Fatal("accepted invalid tracking")
			}
			if len(f.signals) != 0 {
				t.Fatalf("unexpected signals %v", f.signals)
			}
		})
	}
}

func TestFailedRepairPreservesRunningProcess(t *testing.T) {
	f := daemonTest(t)
	if _, err := f.manager.run("start"); err != nil {
		t.Fatal(err)
	}
	delete(f.processes, 102)
	f.manager.save = func(string, []*identity) error { return errors.New("persist failed") }
	if _, err := f.manager.run("start"); err == nil {
		t.Fatal("reported success")
	}
	if f.processes[101] == nil || len(f.processes) != 1 || len(f.signals) != 1 || f.signals[0] != 103 {
		t.Fatal("failed repair touched existing process")
	}
}
