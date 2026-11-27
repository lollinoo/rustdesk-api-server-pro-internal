package util

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

// BinaryExists accepts nonempty regular executable files. An inaccessible or
// unexpected object is an installation error and must never be overwritten.
func BinaryExists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0) {
		return false, fmt.Errorf("%s is not an executable file", path)
	}
	return true, nil
}
