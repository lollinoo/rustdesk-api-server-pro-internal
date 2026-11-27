package rustdesk

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type identity struct {
	PID   int    `json:"pid"`
	Birth string `json:"birth"`
}

type daemonHandle struct {
	identity
	exe   string
	kill  func() error
	close func() error
}

type daemonManager struct {
	dir   string
	open  func(int) (*daemonHandle, error)
	start func(string, string) (*daemonHandle, error)
	save  func(string, []*identity) error
}

func launchDaemon(exe, dir string) (*daemonHandle, error) {
	cmd := exec.Command(exe)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// Linux may briefly expose the parent's executable in /proc immediately
	// after Start. Keep our child unreaped until its executable is visible,
	// which also prevents its PID from being reused during registration.
	deadline := time.Now().Add(time.Second)
	for {
		h, err := openDaemon(cmd.Process.Pid)
		if err == nil {
			if sameExecutable(h.exe, exe) {
				go cmd.Wait()
				return h, nil
			}
			err = fmt.Errorf("expected %s, observed %s", exe, h.exe)
			h.close()
		} else if !errors.Is(err, os.ErrNotExist) {
			killErr := cmd.Process.Kill()
			_ = cmd.Wait()
			return nil, errors.Join(err, killErr)
		}
		if time.Now().After(deadline) {
			killErr := cmd.Process.Kill()
			_ = cmd.Wait()
			return nil, errors.Join(fmt.Errorf("waiting for daemon image: %w", err), killErr)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func saveDaemons(dir string, records []*identity) error {
	file, err := os.CreateTemp(dir, ".daemons-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(records)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "daemons.json"))
}

func readDaemons(dir string) ([]*identity, error) {
	b, err := os.ReadFile(filepath.Join(dir, "daemons.json"))
	if errors.Is(err, os.ErrNotExist) {
		for _, old := range []string{"hbbr.pid", "hbbs.pid"} {
			_, err := os.Lstat(filepath.Join(dir, old))
			if err == nil {
				return nil, fmt.Errorf("legacy %s lacks process identity; verify and stop the old daemons before removing their PID files", old)
			}
			if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
		return make([]*identity, 2), nil
	}
	if err != nil {
		return nil, err
	}
	var records []*identity
	if err := json.Unmarshal(b, &records); err != nil {
		return nil, fmt.Errorf("read daemon identities: %w", err)
	}
	if len(records) != 2 {
		return nil, errors.New("incomplete daemon identity record")
	}
	for _, id := range records {
		if id != nil && (id.PID <= 1 || id.PID > 2147483647 || id.Birth == "") {
			return nil, errors.New("invalid daemon identity")
		}
	}
	return records, nil
}

// Validate both records first. Keep the OS process handles through the signal,
// so a PID recycled after validation cannot receive the signal.
func (m daemonManager) run(action string) (running [2]bool, err error) {
	lock, err := os.OpenFile(filepath.Join(m.dir, ".daemon-lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return running, err
	}
	defer lock.Close()
	if err := lockDaemons(lock); err != nil {
		return running, err
	}
	records, err := readDaemons(m.dir)
	if err != nil {
		return running, err
	}
	relay, rendezvous, err := binaryPaths(m.dir)
	if err != nil {
		return running, err
	}
	paths := []string{relay, rendezvous}
	var handles [2]*daemonHandle
	defer func() {
		for _, h := range handles {
			if h != nil {
				h.close()
			}
		}
	}()
	for i, id := range records {
		if id == nil {
			continue
		}
		h, err := m.open(id.PID)
		if errors.Is(err, os.ErrNotExist) && action != "stop" {
			continue
		}
		if err != nil {
			return running, fmt.Errorf("inspect %s: %w", paths[i], err)
		}
		handles[i] = h
		if h.identity != *id || !sameExecutable(h.exe, paths[i]) {
			return running, fmt.Errorf("process identity changed for %s; verify the stale tracking record", paths[i])
		}
		running[i] = true
	}
	switch action {
	case "status":
		return running, nil
	case "start":
		if running[0] && running[1] {
			return running, nil
		}
		var created []*daemonHandle
		rollback := func(cause error) error {
			for _, h := range created {
				cause = errors.Join(cause, h.kill())
			}
			return cause
		}
		for i, exe := range paths {
			if running[i] {
				continue
			}
			h, err := m.start(exe, m.dir)
			if err != nil {
				return running, rollback(fmt.Errorf("start %s: %w", exe, err))
			}
			handles[i] = h
			created = append(created, h)
			if !sameExecutable(h.exe, exe) {
				return running, rollback(fmt.Errorf("started %s but the process is running %s", exe, h.exe))
			}
			records[i] = &h.identity
		}
		if err := m.save(m.dir, records); err != nil {
			return running, rollback(err)
		}
		return [2]bool{true, true}, nil
	case "stop":
		if !running[0] && !running[1] {
			return running, errors.New("no managed daemons are running")
		}
		for i, h := range handles {
			if h == nil {
				continue
			}
			if err := h.kill(); err != nil {
				return running, err
			}
			records[i] = nil
			running[i] = false
			if err := m.save(m.dir, records); err != nil {
				return running, err
			}
		}
		return running, nil
	default:
		return running, errors.New("unsupported daemon action")
	}
}

func sameExecutable(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

func daemonAction(action string) ([2]bool, error) {
	return (daemonManager{GetRustdeskServerBinDir(), openDaemon, launchDaemon, saveDaemons}).run(action)
}
