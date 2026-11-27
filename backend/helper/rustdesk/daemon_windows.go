package rustdesk

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func lockDaemons(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &windows.Overlapped{})
}

func openDaemon(pid int) (*daemonHandle, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid))
	if err == windows.ERROR_INVALID_PARAMETER {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	if exited.HighDateTime != 0 || exited.LowDateTime != 0 {
		windows.CloseHandle(h)
		return nil, os.ErrNotExist
	}
	name := make([]uint16, 32768)
	size := uint32(len(name))
	if err := windows.QueryFullProcessImageName(h, 0, &name[0], &size); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &daemonHandle{identity: identity{pid, fmt.Sprintf("%08x%08x", created.HighDateTime, created.LowDateTime)}, exe: windows.UTF16ToString(name[:size]), close: func() error { return windows.CloseHandle(h) }, kill: func() error {
		if err := windows.TerminateProcess(h, 1); err != nil {
			return err
		}
		result, err := windows.WaitForSingleObject(h, 5000)
		if err == nil && result != windows.WAIT_OBJECT_0 {
			return errors.New("timed out waiting for daemon exit")
		}
		return err
	}}, nil
}
