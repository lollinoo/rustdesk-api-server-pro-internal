package rustdesk

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func lockDaemons(file *os.File) error { return unix.Flock(int(file.Fd()), unix.LOCK_EX) }

func openDaemon(pid int) (*daemonHandle, error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err == unix.ESRCH {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("open kernel process handle: %w", err)
	}
	proc := "/proc/" + strconv.Itoa(pid)
	exe, err := os.Readlink(proc + "/exe")
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	stat, err := os.ReadFile(proc + "/stat")
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	// /proc/pid/stat field 2 may contain spaces and parentheses. Field 22
	// identifies the start tick relative to this boot.
	end := strings.LastIndexByte(string(stat), ')')
	fields := strings.Fields(string(stat)[end+1:])
	if end < 0 || len(fields) <= 19 {
		unix.Close(fd)
		return nil, errors.New("invalid process creation time")
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	return &daemonHandle{identity: identity{pid, strings.TrimSpace(string(boot)) + ":" + fields[19]}, exe: exe, close: func() error { return unix.Close(fd) }, kill: func() error {
		if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); err != nil && err != unix.ESRCH {
			return err
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			left := time.Until(deadline)
			if left <= 0 {
				return errors.New("timed out waiting for daemon exit")
			}
			n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, int(left.Milliseconds())+1)
			if err == unix.EINTR {
				continue
			}
			if err != nil {
				return err
			}
			if n > 0 {
				return nil
			}
		}
	}}, nil
}
