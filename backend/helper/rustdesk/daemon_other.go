//go:build !linux && !windows

package rustdesk

import (
	"errors"
	"os"
)

func lockDaemons(*os.File) error { return errors.New("daemon management requires Linux or Windows") }
func openDaemon(int) (*daemonHandle, error) {
	return nil, errors.New("daemon management requires Linux or Windows")
}
