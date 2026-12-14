package skills

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/thinkthinking/cli/internal/core/configfile"
)

type InstalledSkill struct {
	Name        string `json:"name"`
	Path        string `json:"path,omitempty"`
	ClaudePath  string `json:"claude_path,omitempty"`
	ClaudeState string `json:"claude_state"`
	Tracked     bool   `json:"tracked"`
}

type Inventory struct {
	Scope string `json:"scope"`
	Destinations
	LockFile  string           `json:"lock_file"`
	LockState string           `json:"lock_state"`
	Skills    []InstalledSkill `json:"skills"`
}

type lockFile struct {
	path, state string
	data        []byte
	doc         map[string]json.RawMessage
	entries     map[string]json.RawMessage
	version     int
}

func readLock(scope string, dirs Destinations) lockFile {
	// Match the lock paths of the pinned npx skills installer.
	base := filepath.Dir(dirs.Path)
	path := filepath.Join(base, ".skill-lock.json")
	if scope == Project {
		path = filepath.Join(filepath.Dir(base), "skills-lock.json")
	} else if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		path = filepath.Join(xdg, "skills", ".skill-lock.json")
	}
	data, state := configfile.ReadForStatus(path, 8<<20)
	lock := lockFile{path: path, data: data, state: state}
	if state == "present" {
		if json.Unmarshal(data, &lock.doc) != nil || json.Unmarshal(lock.doc["skills"], &lock.entries) != nil || lock.entries == nil || json.Unmarshal(lock.doc["version"], &lock.version) != nil || lock.version < 1 || lock.version > 3 || (scope == Project && lock.version > 2) {
			lock.state, lock.entries = "invalid", nil
		} else {
			lock.state = "readable"
		}
	}
	return lock
}

func existsSkill(dir string) bool {
	return configfile.Inspect(filepath.Join(dir, "SKILL.md")) == "present"
}

func ListInstalled(scope string) (Inventory, error) {
	dirs, err := Destination(scope)
	if err != nil {
		return Inventory{}, err
	}
	lock := readLock(scope, dirs)
	out := Inventory{Scope: scope, Destinations: dirs, LockFile: lock.path, LockState: lock.state, Skills: []InstalledSkill{}}
	names := map[string]bool{}
	for _, base := range []string{dirs.Path, dirs.ClaudePath} {
		rows, err := os.ReadDir(base)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return Inventory{}, fmt.Errorf("read installed skills: %w", err)
		}
		for _, row := range rows {
			if row.IsDir() || row.Type()&os.ModeSymlink != 0 {
				if existsSkill(filepath.Join(base, row.Name())) {
					names[row.Name()] = true
				}
			}
		}
	}
	for name := range names {
		canonical, claude := filepath.Join(dirs.Path, name), filepath.Join(dirs.ClaudePath, name)
		s := InstalledSkill{Name: name, ClaudeState: "missing"}
		if existsSkill(canonical) {
			s.Path = canonical
			_, s.Tracked = lock.entries[name]
		}
		if info, err := os.Lstat(claude); err == nil {
			s.ClaudePath = claude
			switch {
			case sameDir(canonical, claude):
				s.ClaudeState = "linked"
			case existsSkill(claude):
				s.ClaudeState = "independent"
			case info.Mode()&os.ModeSymlink != 0:
				s.ClaudeState = "unresolved_or_other_link"
			default:
				s.ClaudeState = "conflict"
			}
		} else if !os.IsNotExist(err) {
			return Inventory{}, fmt.Errorf("inspect Claude Code skill: %w", err)
		}
		out.Skills = append(out.Skills, s)
	}
	slices.SortFunc(out.Skills, func(a, b InstalledSkill) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return out, nil
}
