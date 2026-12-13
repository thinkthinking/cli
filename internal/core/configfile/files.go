// Package configfile provides guarded writes for user-managed configuration files.
package configfile

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func AbsolutePath(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
	}
	return filepath.Abs(p)
}

// Resolve existing dotfile symlinks instead of replacing the links themselves.
func ManagedPath(path string) (string, error) {
	p, err := filepath.EvalSymlinks(path)
	if err == nil {
		return p, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("refusing to replace dangling link: %s", path)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if parent := filepath.Dir(path); parent != path {
		dir, err := ManagedPath(parent)
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, filepath.Base(path)), nil
	}
	return path, nil
}

func ReadOptional(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

// The lock name/protocol is shared with refresh-codex-models.mjs and the bot.
func Lock(paths ...string) (func(), error) {
	slices.Sort(paths)
	var owned []string
	release := func() {
		for _, p := range owned {
			_ = os.Remove(p)
		}
	}
	for _, p := range slices.Compact(paths) {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			release()
			return nil, err
		}
		lock := p + ".lock"
		if err := os.Mkdir(lock, 0700); err != nil {
			release()
			if os.IsExist(err) {
				return nil, fmt.Errorf("update in progress; remove a stale lock only after checking no process is using it: %s", lock)
			}
			return nil, err
		}
		owned = append(owned, lock)
	}
	return release, nil
}

func PrivateTemp(target, pattern string, data []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+pattern)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

type Change struct {
	Path          string
	Before, After []byte
	Backup        string
}

func (c *Change) Changed() bool { return !bytes.Equal(c.Before, c.After) }

func replace(path string, expected, next []byte) error {
	current, err := ReadOptional(path)
	if err != nil {
		return err
	}
	if (current == nil) != (expected == nil) || !bytes.Equal(current, expected) {
		return fmt.Errorf("file changed during update: %s", path)
	}
	if next == nil {
		return os.Remove(path)
	}
	staged, err := PrivateTemp(path, ".*.tmp", next)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	return os.Rename(staged, path)
}

// Called under the locks. If a later replacement fails, restore any file we
// already changed, but never overwrite a concurrent external edit to do so.
func Commit(changes []*Change, backups bool) error {
	for _, c := range changes {
		if backups && c.Changed() && c.Before != nil {
			p, err := PrivateTemp(c.Path, ".bak.*", c.Before)
			if err != nil {
				return err
			}
			c.Backup = p
		}
	}
	var done []*Change
	for _, c := range changes {
		if !c.Changed() {
			continue
		}
		if err := replace(c.Path, c.Before, c.After); err != nil {
			for _, prev := range slices.Backward(done) {
				if rollback := replace(prev.Path, prev.After, prev.Before); rollback != nil {
					err = errors.Join(err, fmt.Errorf("could not roll back %s (backup: %s): %w", prev.Path, prev.Backup, rollback))
				}
			}
			return err
		}
		done = append(done, c)
	}
	return nil
}
