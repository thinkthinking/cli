package codex

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Resolve existing dotfile symlinks instead of replacing the links themselves.
func managedPath(path string) (string, error) {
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
		dir, err := managedPath(parent)
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, filepath.Base(path)), nil
	}
	return path, nil
}

func optionalFile(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

// The lock name/protocol is shared with refresh-codex-models.mjs and the bot.
func lockFiles(paths ...string) (func(), error) {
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

func privateTemp(target, pattern string, data []byte) (string, error) {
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

type change struct {
	path          string
	before, after []byte
	backup        string
}

func (c *change) changed() bool { return !bytes.Equal(c.before, c.after) }

func replace(path string, expected, next []byte) error {
	current, err := optionalFile(path)
	if err != nil {
		return err
	}
	if (current == nil) != (expected == nil) || !bytes.Equal(current, expected) {
		return fmt.Errorf("file changed during update: %s", path)
	}
	if next == nil {
		return os.Remove(path)
	}
	staged, err := privateTemp(path, ".*.tmp", next)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	return os.Rename(staged, path)
}

// Called under the locks. If a later replacement fails, restore any file we
// already changed, but never overwrite a concurrent external edit to do so.
func commit(changes []*change, backups bool) error {
	for _, c := range changes {
		if backups && c.changed() && c.before != nil {
			p, err := privateTemp(c.path, ".bak.*", c.before)
			if err != nil {
				return err
			}
			c.backup = p
		}
	}
	var done []*change
	for _, c := range changes {
		if !c.changed() {
			continue
		}
		if err := replace(c.path, c.before, c.after); err != nil {
			for _, prev := range slices.Backward(done) {
				if rollback := replace(prev.path, prev.after, prev.before); rollback != nil {
					err = errors.Join(err, fmt.Errorf("could not roll back %s (backup: %s): %w", prev.path, prev.backup, rollback))
				}
			}
			return err
		}
		done = append(done, c)
	}
	return nil
}
