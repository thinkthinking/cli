// Package installation identifies the running binary without trusting PATH to
// select a destructive target.
package installation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Location struct {
	Path    string `json:"path"`
	Channel string `json:"channel"`
}

// Inspect resolves parent directory symlinks (e.g. an alias for a managed
// store), but keeps the last component for Lstat and guarded removal.
func Inspect(path string) (Location, os.FileInfo, error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return Location{}, nil, fmt.Errorf("resolve installation directory: %w", err)
	}
	path = filepath.Join(dir, filepath.Base(path))
	info, err := os.Lstat(path)
	if err != nil {
		return Location{}, nil, fmt.Errorf("inspect the running executable: %w", err)
	}
	parts := filepath.ToSlash(path) + "/"
	channel := "native"
	switch {
	case !info.Mode().IsRegular():
		channel = "symlink_or_nonregular"
	case strings.Contains(parts, "/node_modules/"):
		channel = "npm"
	case strings.Contains(parts, "/Cellar/") || strings.Contains(parts, "/Caskroom/"):
		channel = "homebrew"
	case strings.HasPrefix(parts, "/nix/store/") || dir == "/usr/bin" || dir == "/bin" || dir == "/usr/lib" || dir == "/lib" || strings.HasPrefix(dir, "/usr/lib/") || strings.HasPrefix(dir, "/snap/") || strings.HasPrefix(dir, "/var/lib/snapd/"):
		channel = "system"
	}
	return Location{Path: path, Channel: channel}, info, nil
}

func (l Location) Guidance(action string) string {
	switch l.Channel {
	case "npm":
		if action == "uninstall" {
			return "use the original package manager (for npm: npm uninstall -g @thinkthinking/cli)"
		}
		return "use the original package manager (for npm: npm install -g @thinkthinking/cli@latest)"
	case "homebrew", "system":
		return "use the package manager that installed this executable"
	case "symlink_or_nonregular":
		return "the executable is a symlink or not a regular file; use the original installation method"
	default:
		return ""
	}
}

type Removal struct {
	Location
	Status string `json:"status"`
	Hint   string `json:"hint,omitempty"`
}

// Uninstall only ever removes the running native executable. Neither PATH
// alternatives nor adjacent configuration, skills, or shell files are touched.
func Uninstall(path string, apply bool) (Removal, error) {
	location, before, err := Inspect(path)
	if err != nil {
		return Removal{}, err
	}
	result := Removal{Location: location, Status: "preview"}
	if hint := location.Guidance("uninstall"); hint != "" {
		result.Hint, result.Status = hint, "managed"
		if apply {
			return result, errors.New(hint)
		}
		return result, nil
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		result.Hint, result.Status = "remove the native executable manually after closing it", "manual"
		if apply {
			return result, errors.New(result.Hint)
		}
		return result, nil
	}
	if !apply {
		result.Hint = "run again with --yes to remove this binary; configuration and skills will be kept"
		return result, nil
	}
	if now, err := os.Lstat(location.Path); err != nil || !now.Mode().IsRegular() || !os.SameFile(before, now) {
		return result, errors.New("the executable changed before removal; run uninstall again")
	}
	if err := os.Remove(location.Path); err != nil {
		return result, fmt.Errorf("remove executable: %w", err)
	}
	result.Status = "uninstalled"
	return result, nil
}
