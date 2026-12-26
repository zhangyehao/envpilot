package config

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReleaseDownloadRetryAndLimits(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		switch r.URL.Path {
		case "/recover":
			switch n {
			case 1:
				w.Header().Set("Content-Length", "12")
				_, _ = io.WriteString(w, "truncated")
			case 2:
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(503)
			default:
				_, _ = io.WriteString(w, "checksum")
			}
		case "/limited":
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(429)
		case "/overflow":
			_, _ = io.WriteString(w, "too many bytes")
		}
	}))
	defer server.Close()
	if b, err := downloadBytes(server.URL+"/recover", 12); err != nil || string(b) != "checksum" || calls.Load() != 3 {
		t.Fatalf("download: %q, %v, requests=%d", b, err, calls.Load())
	}
	for _, path := range []string{"/limited", "/overflow"} {
		calls.Store(0)
		if b, err := downloadBytes(server.URL+path, 12); err == nil || b != nil || calls.Load() != 1 {
			t.Fatalf("%s: %q, %v, requests=%d", path, b, err, calls.Load())
		}
	}
}

func testArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var output bytes.Buffer
	gz := gzip.NewWriter(&output)
	tarWriter := tar.NewWriter(gz)
	for name, body := range files {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0700, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	_ = tarWriter.Close()
	_ = gz.Close()
	return output.Bytes()
}

func TestArchiveTraversalRejected(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "test.tar.gz")
	data := testArchive(t, map[string]string{"../outside": "must not be written"})
	_ = os.WriteFile(archive, data, 0600)
	if err := extractPackage(archive, dir, ".tar.gz"); err == nil {
		t.Fatal("archive traversal accepted")
	}
}

func TestInstallCoreUsesSelectedExecutable(t *testing.T) {
	home := testHome(t)
	root := filepath.Join(home, "checkout")
	name := "envpilot-core"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "VERSION"), []byte("0.5.1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", name), []byte("stale helper"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := InstallCore(root); err != nil {
		t.Fatal(err)
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	running, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(filepath.Join(home, ".local", "lib", "envpilot", "0.5.1", name))
	if err != nil || !bytes.Equal(running, copied) {
		t.Fatal("installed helper differs from selected executable", err)
	}
}

func TestBundleUpdateTransaction(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable fixtures; native Windows installation has a separate integration test")
	}
	for _, mode := range []string{"checksum-failure", "migration-failure", "success", "gitee-public"} {
		t.Run(mode, func(t *testing.T) {
			home := testHome(t)
			root := filepath.Join(home, "old-release")
			_ = os.MkdirAll(root, 0700)
			_ = os.WriteFile(filepath.Join(root, "VERSION"), []byte("0.4.0\n"), 0600)
			profile := filepath.Join(home, ".bashrc")
			_ = os.WriteFile(profile, []byte("original"), 0600)
			script := "#!/bin/sh\nprintf modified > \"$HOME/.bashrc\"\n"
			if mode == "migration-failure" {
				script += "exit 1\n"
			}
			archive := testArchive(t, map[string]string{
				"envpilot-0.4.1/VERSION":           "0.4.1\n",
				"envpilot-0.4.1/bin/envpilot-core": "#!/bin/sh\nif [ \"$1\" = refresh ]; then touch \"$HOME/new-core-refreshed\"; fi\nexit 0\n",
				"envpilot-0.4.1/envpilot.sh":       script,
			})
			digest := sha256.Sum256(archive)
			checksum := hex.EncodeToString(digest[:])
			if mode == "checksum-failure" {
				checksum = strings.Repeat("0", 64)
			}
			name := "envpilot-0.4.1-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
			oldTransport := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = oldTransport })
			http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "" {
					t.Error("release fetch transmitted a credential")
				}
				var body []byte
				switch {
				case mode == "gitee-public" && strings.HasPrefix(r.URL.Path, "/api/"):
					return &http.Response{StatusCode: 403, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
				case mode == "gitee-public" && strings.HasSuffix(r.URL.Path, "/releases/latest"):
					return &http.Response{StatusCode: 302, Request: r, Header: http.Header{"Location": []string{"/zhangyehao0422/envpilot/releases/tag/v0.4.1"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
				case strings.HasSuffix(r.URL.Path, "/latest"):
					body = []byte(`{"tag_name":"v0.4.1","draft":false,"prerelease":false}`)
				case strings.HasSuffix(r.URL.Path, "/SHA256SUMS"):
					body = []byte(checksum + "  " + name + "\n")
				default:
					body = archive
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}, nil
			})
			c := Defaults()
			if mode == "gitee-public" {
				c.Install.ReleaseSource = "gitee"
			}
			err := BundleUpdate(c, root, filepath.Join(Dir(), "config.yaml"))
			body, _ := os.ReadFile(profile)
			if mode == "success" || mode == "gitee-public" {
				if err != nil || string(body) != "modified" {
					t.Fatalf("successful update failed: %v", err)
				}
				if _, err := os.Stat(filepath.Join(home, "new-core-refreshed")); err != nil {
					t.Fatal("new helper did not finish package refresh", err)
				}
			} else {
				if err == nil {
					t.Fatal("invalid update succeeded")
				}
				if string(body) != "original" {
					t.Fatal("failed update did not preserve original profile")
				}
			}
		})
	}
}
