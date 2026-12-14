// Package upgrade updates a native installation using the same GitHub Release
// artifacts as the shell installer, without downloading or running a script.
package upgrade

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/thinkthinking/cli/internal/core/installation"
	"golang.org/x/mod/semver"
)

const (
	releases = "https://github.com/thinkthinking/cli/releases"
	binary   = "thinkthinking"
)

const (
	UpToDate        = "up_to_date"
	NewerThanLatest = "newer_than_latest"
	UpdateAvailable = "update_available"
	Upgraded        = "upgraded"
)

type Result struct {
	Status         string `json:"status"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	Path           string `json:"path,omitempty"`
}

func Run(ctx context.Context, current string, check bool) (Result, error) {
	client := &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("unexpected GitHub Release redirect")
		}
		switch req.URL.Host {
		case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		default:
			return errors.New("unexpected GitHub Release download host")
		}
	}}
	return (updater{
		base: releases, client: client, executable: os.Executable, os: runtime.GOOS, arch: runtime.GOARCH,
	}).run(ctx, current, check)
}

type updater struct {
	base       string
	client     *http.Client
	executable func() (string, error)
	os, arch   string
}

// semver also accepts abbreviated tags such as v1.2, which are not GoReleaser versions.
func versionTag(v string) string {
	v = "v" + strings.TrimPrefix(v, "v")
	core := strings.SplitN(strings.SplitN(v, "+", 2)[0], "-", 2)[0]
	if strings.Count(core, ".") != 2 || !semver.IsValid(v) {
		return ""
	}
	return v
}

func (u updater) latest(ctx context.Context) (string, error) {
	// Read the same stable-release redirect as install.sh, without following
	// it to the release HTML or using the rate-limited GitHub API.
	client := *u.client
	client.Timeout = 15 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := get(ctx, &client, u.base+"/latest")
	if err != nil {
		return "", fmt.Errorf("look up the latest GitHub Release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusMovedPermanently && resp.StatusCode != http.StatusTemporaryRedirect && resp.StatusCode != http.StatusPermanentRedirect {
		return "", fmt.Errorf("could not find a stable GitHub Release (HTTP %d)", resp.StatusCode)
	}
	location, err := resp.Location()
	if err != nil {
		return "", fmt.Errorf("read release redirect: %w", err)
	}
	tag, ok := strings.CutPrefix(location.String(), u.base+"/tag/")
	if !ok || tag == "" || versionTag(tag) != tag || semver.Prerelease(tag) != "" || semver.Build(tag) != "" {
		return "", errors.New("GitHub did not redirect to a stable release tag")
	}
	return tag, nil
}

func (u updater) run(ctx context.Context, current string, check bool) (Result, error) {
	currentTag := versionTag(current)
	if currentTag == "" {
		return Result{}, errors.New("this build has no release version; install a published thinkthinking release first")
	}
	latest, err := u.latest(ctx)
	if err != nil {
		return Result{}, err
	}
	result := Result{CurrentVersion: strings.TrimPrefix(currentTag, "v"), LatestVersion: strings.TrimPrefix(latest, "v")}
	switch semver.Compare(currentTag, latest) {
	case 0:
		result.Status = UpToDate
	case 1:
		result.Status = NewerThanLatest
	default:
		result.Status = UpdateAvailable
		if !check {
			result.Path, err = u.replace(ctx, latest)
			if err != nil {
				return Result{}, err
			}
			result.Status = Upgraded
		}
	}
	return result, nil
}

func (u updater) replace(ctx context.Context, tag string) (string, error) {
	if (u.os != "darwin" && u.os != "linux") || (u.arch != "arm64" && u.arch != "amd64") {
		return "", fmt.Errorf("native self-upgrade is not supported on %s/%s; use your package manager or the matching GitHub Release asset", u.os, u.arch)
	}
	path, err := u.executable()
	if err != nil {
		return "", fmt.Errorf("locate the running executable: %w", err)
	}
	location, info, err := installation.Inspect(path)
	if err != nil {
		return "", err
	}
	if hint := location.Guidance("upgrade"); hint != "" {
		return "", errors.New(hint)
	}
	path = location.Path
	dir := filepath.Dir(path)

	stage, err := os.MkdirTemp(dir, ".thinkthinking-upgrade-")
	if err != nil {
		return "", fmt.Errorf("cannot stage an update in %s: %w; use the original installer if the directory is not writable", dir, err)
	}
	defer os.RemoveAll(stage)
	asset := fmt.Sprintf("%s_%s_%s_%s.tar.gz", binary, tag[1:], u.os, u.arch)
	base := u.base + "/download/" + tag + "/"
	checksums, err := u.asset(ctx, base+"checksums.txt")
	if err != nil {
		return "", fmt.Errorf("download release checksums: %w", err)
	}
	want, err := checksum(checksums, asset)
	checksums.Close()
	if err != nil {
		return "", err
	}
	archive := filepath.Join(stage, asset)
	if err := u.download(ctx, base+asset, archive, want); err != nil {
		return "", err
	}
	candidate := filepath.Join(stage, binary)
	if err := extract(archive, candidate); err != nil {
		return "", fmt.Errorf("extract the release binary: %w", err)
	}
	if err := verifyVersion(ctx, candidate, tag); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if now, err := os.Lstat(path); err != nil || !os.SameFile(info, now) {
		return "", errors.New("the executable changed while downloading; run upgrade again")
	}
	// The staged file is on the same filesystem as the running executable.
	if err := os.Rename(candidate, path); err != nil {
		return "", fmt.Errorf("replace the executable: %w", err)
	}
	return path, nil
}

func get(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		// Don't include a signed asset URL (possibly supplied via a redirect).
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
	}
	return resp, err
}

func (u updater) asset(ctx context.Context, address string) (io.ReadCloser, error) {
	resp, err := get(ctx, u.client, address)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func checksum(r io.Reader, name string) (string, error) {
	const limit = 64 << 10
	limited := &io.LimitedReader{R: r, N: limit + 1}
	scanner := bufio.NewScanner(limited)
	var hash string
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || fields[1] != name {
			continue
		}
		if decoded, err := hex.DecodeString(fields[0]); hash != "" || err != nil || len(decoded) != sha256.Size {
			return "", fmt.Errorf("invalid or duplicate checksum for %s", name)
		}
		hash = strings.ToLower(fields[0])
	}
	if scanner.Err() != nil || limited.N == 0 {
		return "", errors.New("release checksums are unreadable or larger than 64 KiB")
	}
	if hash == "" {
		return "", fmt.Errorf("missing checksum for %s", name)
	}
	return hash, nil
}

func (u updater) download(ctx context.Context, address, path, want string) error {
	body, err := u.asset(ctx, address)
	if err != nil {
		return fmt.Errorf("download release archive: %w", err)
	}
	defer body.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	const limit = 64 << 20
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, limit+1))
	closeErr := f.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return fmt.Errorf("save release archive: %w", err)
	}
	if n > limit {
		return errors.New("release archive is larger than 64 MiB")
	}
	if hex.EncodeToString(hash.Sum(nil)) != want {
		return errors.New("release archive checksum mismatch; installation unchanged")
	}
	return nil
}

func extract(archive, candidate string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	const limit = 128 << 20
	limited := &io.LimitedReader{R: gz, N: limit + 1}
	r := tar.NewReader(limited)
	found := false
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		// Don't materialize archive paths or follow links; only this file is needed.
		if strings.TrimPrefix(h.Name, "./") != binary {
			continue
		}
		if found || h.Typeflag != tar.TypeReg || h.Size < 1 || h.Size > limited.N {
			return errors.New("unexpected executable entry in release archive")
		}
		out, err := os.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyN(out, r, h.Size)
		if err := errors.Join(copyErr, out.Close()); err != nil {
			return err
		}
		found = true
	}
	if limited.N == 0 {
		return errors.New("unpacked archive is larger than 128 MiB")
	}
	if !found {
		return errors.New("release archive did not contain the executable")
	}
	return nil
}

func verifyVersion(ctx context.Context, candidate, tag string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, candidate, "--version", "--json")
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("downloaded binary failed its version check: %w", err)
	}
	var version struct {
		OK   bool
		Data struct{ Name, Version string }
	}
	if json.Unmarshal(data, &version) != nil || !version.OK || version.Data.Name != binary || versionTag(version.Data.Version) != tag {
		return fmt.Errorf("downloaded binary did not identify itself as %s %s", binary, tag)
	}
	return nil
}
