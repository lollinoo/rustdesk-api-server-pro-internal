package rustdesk

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"rustdesk-api-server-pro/helper/github"
	"rustdesk-api-server-pro/util"
)

func TestStagedRelease(t *testing.T) {
	var archive bytes.Buffer
	zipfile := zip.NewWriter(&archive)
	for _, name := range []string{"amd64/hbbr", "amd64/hbbs"} {
		f, err := zipfile.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zipfile.Close(); err != nil {
		t.Fatal(err)
	}
	const meta = "http://releases.invalid/release"
	const asset = "http://assets.invalid/pair.zip"
	for _, failure := range []string{"response", "partial", "digest", "publish"} {
		t.Run(failure, func(t *testing.T) {
			fail := true
			var metadata, downloads int
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.String() {
				case meta:
					metadata++
					digest := fmt.Sprintf("sha256:%x", sha256.Sum256(archive.Bytes()))
					if fail && failure == "digest" {
						digest = "sha256:bad"
					}
					json.NewEncoder(w).Encode(github.Release{Assets: []github.Asset{{Name: "rustdesk-server-linux-amd64.zip", BrowserDownloadURL: asset, Size: archive.Len(), Digest: digest}}})
				case asset:
					downloads++
					if fail && failure == "response" {
						w.WriteHeader(503)
						return
					}
					if fail && failure == "partial" {
						w.Write(archive.Bytes()[:16])
						return
					}
					w.Write(archive.Bytes())
				default:
					t.Errorf("unexpected request %s", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer proxy.Close()
			client, err := util.ReleaseClient(proxy.URL)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "rustdesk-server-linux-amd64.zip"), []byte("stale archive"), 0600); err != nil {
				t.Fatal(err)
			}
			if failure == "publish" {
				if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "bin", "preserved"), []byte("old"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := installRelease(client, dir, meta, "linux", "amd64"); err == nil {
				t.Fatal("failed install reported success")
			}
			if _, err := os.Stat(filepath.Join(dir, "bin", "hbbr")); !os.IsNotExist(err) {
				t.Fatal("partially published daemon", err)
			}
			if failure == "publish" {
				if b, err := os.ReadFile(filepath.Join(dir, "bin", "preserved")); err != nil || string(b) != "old" {
					t.Fatal("existing installation changed")
				}
				os.RemoveAll(filepath.Join(dir, "bin"))
			}
			fail = false
			if err := installRelease(client, dir, meta, "linux", "amd64"); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"hbbr", "hbbs"} {
				if ok, err := util.BinaryExists(filepath.Join(dir, "bin", name)); err != nil || !ok {
					t.Fatal(name, err)
				}
			}
			if metadata != 2 || downloads != 2 {
				t.Fatalf("proxy handled %d metadata and %d download requests", metadata, downloads)
			}
		})
	}
}

func TestRejectNonRegularMember(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "release.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	h := &zip.FileHeader{Name: "notes"}
	h.SetMode(os.ModeSymlink | 0600)
	if _, err := w.CreateHeader(h); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extractBinaries(archive, dir, "amd64", ""); err == nil {
		t.Fatal("accepted nonregular archive member")
	}
}

func TestReleaseProxyValidation(t *testing.T) {
	for _, s := range []string{"host-only", "http://", "http://localhost:99999", "ftp://localhost"} {
		if _, err := util.ReleaseClient(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestBinaryExists(t *testing.T) {
	dir := t.TempDir()
	if ok, err := util.BinaryExists(dir); ok || err == nil {
		t.Error("accepted directory")
	}
	file := filepath.Join(dir, "binary")
	if ok, err := util.BinaryExists(file); ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := os.WriteFile(file, []byte("binary"), 0700); err != nil {
		t.Fatal(err)
	}
	if ok, err := util.BinaryExists(file); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
}

func TestInaccessibleBinaryPath(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "private")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(blocked, "daemon")
	if err := os.WriteFile(file, []byte("binary"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(blocked, 0000); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0700) })
	if _, err := os.Lstat(file); !os.IsPermission(err) {
		t.Skip("filesystem permits access to the restricted directory")
	}
	if ok, err := util.BinaryExists(file); ok || !os.IsPermission(err) {
		t.Fatalf("restricted path returned %v, %v", ok, err)
	}
}
