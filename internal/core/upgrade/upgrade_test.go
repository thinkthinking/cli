package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

const fixtureAsset = "thinkthinking_1.10.0_darwin_arm64.tar.gz"

func TestCompareOnly(t *testing.T) {
	for _, tc := range []struct {
		current string
		check   bool
		status  string
	}{
		{"1.9.0", true, UpdateAvailable},
		{"v1.10.0-rc.2", true, UpdateAvailable},
		{"v1.10.0+build", false, UpToDate},
		{"1.11.0", false, NewerThanLatest},
	} {
		t.Run(tc.current, func(t *testing.T) {
			u := fixtureServer(t, "tag/v1.10.0", func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("made a download request: %s", r.URL.Path)
				http.NotFound(w, r)
			})
			u.executable = func() (string, error) {
				t.Error("no-op should not inspect the executable")
				return "", fmt.Errorf("unexpected call")
			}
			if got, err := u.run(t.Context(), tc.current, tc.check); err != nil || got.Status != tc.status || got.LatestVersion != "1.10.0" || got.Path != "" {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestRejectInvalidReleaseTag(t *testing.T) {
	for _, target := range []string{"tag/v1.10", "tag/v01.10.0", "tag/v1.10.0-rc.2", "tag/v1.10.0?other=1", "https://example.com/tag/v1.10.0"} {
		t.Run(target, func(t *testing.T) {
			u := fixtureServer(t, target, http.NotFound)
			if _, err := u.run(t.Context(), "1.9.0", true); err == nil || !strings.Contains(err.Error(), "stable release tag") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestReplaceNative(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native replacement runs only on Unix")
	}
	const old = "existing binary"
	const newOK = `#!/bin/sh
printf '%s\n' '{"ok":true,"data":{"name":"thinkthinking","version":"1.10.0"}}'
`
	for _, tc := range []struct {
		name, script, assetEntry, selectedHash, wantError string
	}{
		{name: "valid", script: newOK, assetEntry: "thinkthinking"},
		{name: "wrong checksum", script: newOK, assetEntry: "thinkthinking", selectedHash: strings.Repeat("0", 64), wantError: "checksum mismatch"},
		{name: "wrong version", script: strings.Replace(newOK, "1.10.0", "1.9.1", 1), assetEntry: "thinkthinking", wantError: "did not identify itself"},
		{name: "version execution fails", script: "#!/bin/sh\nexit 1\n", assetEntry: "thinkthinking", wantError: "failed its version check"},
		{name: "outside archive path", script: newOK, assetEntry: "../thinkthinking", wantError: "release archive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			archive := archiveBytes(t, tc.assetEntry, tc.script)
			hash := tc.selectedHash
			if hash == "" {
				hash = fmt.Sprintf("%x", sha256.Sum256(archive))
			}
			var downloads atomic.Int32
			u := fixtureServer(t, "tag/v1.10.0", func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/releases/download/v1.10.0/checksums.txt":
					fmt.Fprintf(w, "%s  %s\n", hash, fixtureAsset)
				case "/releases/download/v1.10.0/" + fixtureAsset:
					downloads.Add(1)
					_, _ = w.Write(archive)
				default:
					http.NotFound(w, r)
				}
			})
			dir := t.TempDir()
			// Use a non-default install directory and binary filename.
			path := filepath.Join(dir, "my CLI")
			if err := os.WriteFile(path, []byte(old), 0755); err != nil {
				t.Fatal(err)
			}
			u.executable = func() (string, error) { return path, nil }
			got, err := u.run(t.Context(), "1.9.0", false)
			installed, readErr := os.ReadFile(path)
			if readErr != nil || downloads.Load() != 1 {
				t.Fatalf("read: %v; downloads: %d", readErr, downloads.Load())
			}
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || string(installed) != old {
					t.Fatalf("original bytes must be preserved: %q, %v", installed, err)
				}
			} else {
				canonical, _ := filepath.EvalSymlinks(path)
				if err != nil || got.Status != Upgraded || got.Path != canonical || string(installed) != tc.script {
					t.Fatalf("replacement: %+v, %q, %v", got, installed, err)
				}
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Fatalf("unexpected files left behind: %v, %v", entries, err)
			}
		})
	}
}

func TestRejectManagedInstallation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native replacement runs only on Unix")
	}
	dir := filepath.Join(t.TempDir(), "node_modules", "@thinkthinking", "cli-darwin-arm64")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "thinkthinking")
	if err := os.WriteFile(path, []byte("managed"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(dir, "symlink")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, os, want string }{
		{path, "darwin", "npm install -g"},
		{filepath.Join(dir, "symlink"), "darwin", "symlink"},
		{path, "windows", "not supported"},
	} {
		u := fixtureServer(t, "tag/v1.10.0", func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("made a download request: %s", r.URL.Path)
			http.NotFound(w, r)
		})
		u.os = tc.os
		u.executable = func() (string, error) { return tc.path, nil }
		if _, err := u.run(t.Context(), "1.9.0", false); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("got %v, want %s", err, tc.want)
		}
	}
}

func fixtureServer(t *testing.T, redirect string, assets http.HandlerFunc) updater {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", redirect)
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/", assets)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return updater{base: server.URL + "/releases", client: server.Client(), os: "darwin", arch: "arm64"}
}

func archiveBytes(t *testing.T, name, script string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tarWriter := tar.NewWriter(gz)
	if err := tarWriter.WriteHeader(&tar.Header{Name: name, Size: int64(len(script)), Mode: 0755, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write([]byte(script)); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
