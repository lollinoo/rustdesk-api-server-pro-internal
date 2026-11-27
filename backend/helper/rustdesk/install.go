package rustdesk

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"rustdesk-api-server-pro/helper/github"
	"rustdesk-api-server-pro/util"
)

func releaseLayout(goos, arch string) (archive, folder, ext string, err error) {
	switch {
	case goos == "linux" && arch == "amd64":
		return "rustdesk-server-linux-amd64.zip", "amd64", "", nil
	case goos == "linux" && arch == "arm64":
		return "rustdesk-server-linux-arm64v8.zip", "arm64v8", "", nil
	case goos == "windows" && arch == "amd64":
		return "rustdesk-server-windows-x86_64.zip", "x86_64", ".exe", nil
	default:
		return "", "", "", fmt.Errorf("unsupported RustDesk server platform %s/%s", goos, arch)
	}
}

func Install(client *http.Client, dir, version string) error {
	return installRelease(client, dir, github.ReleaseURL("rustdesk/rustdesk-server", version), runtime.GOOS, runtime.GOARCH)
}

func installRelease(client *http.Client, dir, endpoint, goos, arch string) error {
	archive, folder, ext, err := releaseLayout(goos, arch)
	if err != nil {
		return err
	}
	relay, rendezvous, err := binaryPaths(dir)
	if err != nil {
		return err
	}
	haveRelay, err := util.BinaryExists(relay)
	if err != nil {
		return err
	}
	haveRendezvous, err := util.BinaryExists(rendezvous)
	if err != nil {
		return err
	}
	if haveRelay && haveRendezvous {
		return nil
	}
	release, err := github.GetRelease(client, endpoint)
	if err != nil {
		return err
	}
	for _, asset := range release.Assets {
		if asset.Name == archive || (goos == "windows" && asset.Name == strings.TrimSuffix(archive, ".zip")+"-unsigned.zip") {
			return installAsset(client, dir, folder, ext, asset)
		}
	}
	return fmt.Errorf("release %s does not contain %s", release.TagName, archive)
}

func installAsset(client *http.Client, dir, folder, ext string, asset github.Asset) error {
	if asset.Size <= 0 {
		return errors.New("missing release asset size")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	archive := filepath.Join(stage, "release.zip")
	if err := download(client, asset, archive); err != nil {
		return err
	}
	pair := filepath.Join(stage, "bin")
	if err := os.Mkdir(pair, 0700); err != nil {
		return err
	}
	if err := extractBinaries(archive, pair, folder, ext); err != nil {
		return err
	}
	// Publishing this directory exposes both binaries in one filesystem operation.
	return os.Rename(pair, filepath.Join(dir, "bin"))
}

func download(client *http.Client, asset github.Asset, filename string) error {
	resp, err := util.GetReleaseResponse(client, asset.BrowserDownloadURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, int64(asset.Size)+1))
	if err := errors.Join(copyErr, f.Close()); err != nil {
		return err
	}
	if written != int64(asset.Size) {
		return errors.New("release asset size mismatch")
	}
	if asset.Digest != "" && asset.Digest != "sha256:"+hex.EncodeToString(h.Sum(nil)) {
		return errors.New("release asset digest mismatch")
	}
	return nil
}

func extractBinaries(archive, stage, folder, ext string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	expected := map[string]string{folder + "/hbbr" + ext: "hbbr" + ext, folder + "/hbbs" + ext: "hbbs" + ext}
	seen := map[string]bool{}
	for _, member := range reader.File {
		name := strings.TrimSuffix(member.Name, "/")
		if !fs.ValidPath(name) || name == "." || !filepath.IsLocal(filepath.FromSlash(name)) || strings.ContainsAny(name, "\\:") || (!member.Mode().IsRegular() && !member.Mode().IsDir()) {
			return fmt.Errorf("invalid release archive member")
		}
		// Only these two literal basenames may produce files in the private stage.
		base, needed := expected[name]
		if !needed {
			continue
		}
		if seen[name] {
			return errors.New("duplicate release executable")
		}
		seen[name] = true
		if member.FileInfo().IsDir() || member.UncompressedSize64 == 0 || member.UncompressedSize64 > 256<<20 {
			return errors.New("invalid release executable")
		}
		if err := extractMember(member, filepath.Join(stage, base)); err != nil {
			return err
		}

	}
	if len(seen) != len(expected) {
		return errors.New("release archive is missing a daemon executable")
	}
	return nil
}

func extractMember(member *zip.File, destination string) error {
	input, err := member.Open()
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(output, io.LimitReader(input, 256<<20+1))
	if err := errors.Join(copyErr, output.Close()); err != nil {
		return err
	}
	if uint64(n) != member.UncompressedSize64 {
		return fmt.Errorf("invalid size for %s", path.Base(member.Name))
	}
	return nil
}
