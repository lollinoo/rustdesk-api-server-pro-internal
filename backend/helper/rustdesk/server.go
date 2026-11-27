package rustdesk

import (
	"fmt"
	"os"

	"path"
	"path/filepath"
	"runtime"
)

func GetRustdeskServerBinDir() string {
	pwd, _ := os.Getwd()
	return path.Join(pwd, "rustdesk-server")
}

func binaryPaths(dir string) (string, string, error) {
	info, err := os.Lstat(filepath.Join(dir, "bin"))
	if err == nil {
		if !info.IsDir() {
			return "", "", fmt.Errorf("invalid RustDesk binary directory")
		}
		dir = filepath.Join(dir, "bin")
	} else if !os.IsNotExist(err) {
		return "", "", err
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	return filepath.Join(dir, "hbbr"+ext), filepath.Join(dir, "hbbs"+ext), nil
}

func StartServer() error       { _, err := daemonAction("start"); return err }
func StopServer() error        { _, err := daemonAction("stop"); return err }
func Status() ([2]bool, error) { return daemonAction("status") }

func Keys() (public, private string) {
	publicKeysBytes, err := os.ReadFile(path.Join(GetRustdeskServerBinDir(), "id_ed25519.pub"))
	if err != nil {
		return "", ""
	}

	privateKeysBytes, err := os.ReadFile(path.Join(GetRustdeskServerBinDir(), "id_ed25519"))
	if err != nil {
		return "", ""
	}

	public = string(publicKeysBytes)

	private = string(privateKeysBytes)

	return public, private
}
