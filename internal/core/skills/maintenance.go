package skills

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/thinkthinking/cli/internal/core/configfile"
)

type Maintenance struct {
	Scope    string         `json:"scope"`
	LockFile string         `json:"lock_file"`
	Skills   []ManagedSkill `json:"skills"`
	lock     lockFile
}

type ManagedSkill struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	ClaudeLink string `json:"claude_link,omitempty"`
	Source     string `json:"source,omitempty"`
	dirInfo    os.FileInfo
	linkInfo   os.FileInfo
}

type lockEntry struct {
	Source, SourceType, SourceURL, SourceBaseURL, Ref string
	ComputedHash, SkillName, InstallMode              string
	Via                                               json.RawMessage
}

// PlanMaintenance takes exact skill paths from the selected scope, not a
// remote catalog, shell glob, or alternative same-name skill in another scope.
func PlanMaintenance(scope string, names []string, updating bool) (Maintenance, error) {
	dirs, err := Destination(scope)
	if err != nil {
		return Maintenance{}, err
	}
	if len(names) == 0 {
		return Maintenance{}, errors.New("specify at least one installed skill name")
	}
	if scope == Project {
		if global, err := Destination(Global); err == nil && sameDir(dirs.Path, global.Path) {
			return Maintenance{}, errors.New("project and global stores point to the same directory; use --scope global or move to a project directory")
		}
	}
	base, err := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(dirs.Path)))
	if err != nil {
		return Maintenance{}, fmt.Errorf("resolve the selected skill scope: %w", err)
	}
	roots := []string{dirs.Path}
	if scope == Project {
		roots = append(roots, dirs.ClaudePath)
	}
	for _, root := range roots {
		resolved, err := configfile.ManagedPath(root)
		if err != nil {
			return Maintenance{}, fmt.Errorf("resolve the skill store: %w", err)
		}
		rel, err := filepath.Rel(base, resolved)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			return Maintenance{}, fmt.Errorf("the skill store resolves outside its scope: %s", root)
		}
	}
	lock := readLock(scope, dirs)
	if lock.state != "readable" {
		return Maintenance{}, fmt.Errorf("cannot use %s skills lock (%s): %s", scope, lock.state, lock.path)
	}
	m := Maintenance{Scope: scope, LockFile: lock.path, lock: lock}
	seen := map[string]bool{}
	for _, name := range names {
		if !namePattern.MatchString(name) || seen[name] {
			return Maintenance{}, fmt.Errorf("invalid or duplicate skill name: %q", name)
		}
		seen[name] = true
		if filepath.Base(name) != name || !filepath.IsLocal(name) {
			return Maintenance{}, fmt.Errorf("unsafe skill name: %q", name)
		}
		path, claude := dirs.skillDirs(name)
		if filepath.Base(path) != name { // Do not collapse two lock identities to one path.
			return Maintenance{}, fmt.Errorf("use the canonical skill folder name: %s", filepath.Base(path))
		}
		var entry lockEntry
		if raw, ok := lock.entries[name]; !ok || json.Unmarshal(raw, &entry) != nil || entry.SourceType == "" || entry.Source == "" {
			return Maintenance{}, fmt.Errorf("%s is not tracked in the %s skills lock", name, scope)
		}
		if entry.SourceType == "local" || entry.SourceType == "node_modules" || (len(entry.Via) != 0 && string(entry.Via) != "null") {
			return Maintenance{}, fmt.Errorf("%s is managed by a local source or package; use its original installation method", name)
		}
		info, err := os.Lstat(path)
		md, mdErr := os.Lstat(filepath.Join(path, "SKILL.md"))
		if err != nil || !info.IsDir() || mdErr != nil || !md.Mode().IsRegular() {
			return Maintenance{}, fmt.Errorf("%s has no regular canonical skill directory and SKILL.md at %s", name, path)
		}
		item := ManagedSkill{Name: name, Path: path, dirInfo: info}
		if link, err := os.Lstat(claude); err == nil {
			if link.Mode()&os.ModeSymlink == 0 || !sameDir(path, claude) {
				return Maintenance{}, fmt.Errorf("refusing to touch %s: Claude Code path is not a link to this skill: %s", name, claude)
			}
			item.ClaudeLink, item.linkInfo = claude, link
		} else if !os.IsNotExist(err) {
			return Maintenance{}, fmt.Errorf("inspect Claude Code link: %w", err)
		}
		if scope == Project {
			hash, err := skillHash(path)
			if err != nil || lock.version != 2 || hash != entry.ComputedHash {
				return Maintenance{}, fmt.Errorf("%s has local changes or its contents cannot be verified against the project lock; not modifying it", name)
			}
		}
		if updating {
			item.Source, err = updateSource(name, entry)
			if err != nil {
				return Maintenance{}, err
			}
		}
		m.Skills = append(m.Skills, item)
	}
	return m, nil
}

func updateSource(name string, e lockEntry) (string, error) {
	err := fmt.Errorf("%s has no supported remote update source; use its original installation method", name)
	if (e.SkillName != "" && e.SkillName != name) || e.InstallMode == "copy" {
		return "", err
	}
	source := e.SourceURL
	switch e.SourceType {
	case "github":
		if source == "" && sourcePattern.MatchString(e.Source) && !strings.Contains(e.Source, ":") {
			source = "https://github.com/" + e.Source
		}
	case "well-known":
		if e.SourceBaseURL != "" {
			source = e.SourceBaseURL
		}
	case "git", "gitlab", "download":
	default:
		return "", err
	}
	u, parseErr := url.Parse(source)
	if parseErr != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.HasSuffix(source, "#") || strings.Contains(u.Path, "..") || strings.ContainsAny(source, " \n\r\t") {
		return "", err
	}
	if e.Ref != "" {
		if e.SourceType != "github" && e.SourceType != "gitlab" && e.SourceType != "git" {
			return "", err
		}
		// '@' separates the optional skill selector in upstream's parser.
		source += "#" + strings.ReplaceAll(url.PathEscape(e.Ref), "@", "%40")
	}
	return source, nil
}

func (m Maintenance) Update(ctx context.Context) (*Report, error) {
	r, err := (Plan{}).Start(m.Scope)
	if err != nil {
		return nil, err
	}
	for _, item := range m.Skills {
		if ctx.Err() != nil {
			break
		}
		if !unchanged(item.Path, item.dirInfo) || (item.ClaudeLink != "" && !unchanged(item.ClaudeLink, item.linkInfo)) {
			r.Failed = append(r.Failed, item.Name+": installation changed during update")
			continue
		}
		target := Target{Entry: Entry{Name: item.Name, Source: item.Source}, Members: []string{item.Name}}
		r.run(ctx, target, true)
	}
	return r, nil
}

func unchanged(path string, before os.FileInfo) bool {
	now, err := os.Lstat(path)
	return err == nil && os.SameFile(before, now)
}

// Remove detaches only the reviewed canonical folders and their matching
// Claude links. If updating the lock fails, put everything back. Other agent
// directories are intentionally not traversed or removed.
func (m Maintenance) Remove() error {
	// Same exclusive lock filename/protocol as skills@1.10.1. Never break
	// a foreign lock or rewrite a symlinked lockfile here.
	if info, err := os.Lstat(m.lock.path); err != nil || !info.Mode().IsRegular() {
		return errors.New("expected a regular skills lock file; not removing anything")
	}
	mutex := m.lock.path + ".lock"
	f, err := os.OpenFile(mutex, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("lock skills metadata: %w", err)
	}
	mutexInfo, statErr := f.Stat()
	_ = f.Close()
	if statErr != nil {
		_ = os.Remove(mutex)
		return fmt.Errorf("inspect skills metadata lock: %w", statErr)
	}
	release := func() {
		if unchanged(mutex, mutexInfo) {
			_ = os.Remove(mutex)
		}
	}
	defer release()

	entries := make(map[string]json.RawMessage, len(m.lock.entries))
	for name, entry := range m.lock.entries {
		entries[name] = entry
	}
	for _, item := range m.Skills {
		delete(entries, item.Name)
	}
	doc := make(map[string]json.RawMessage, len(m.lock.doc))
	for name, value := range m.lock.doc {
		doc[name] = value
	}
	doc["skills"], err = json.Marshal(entries)
	if err != nil {
		return err
	}
	after, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	after = append(after, '\n')
	current, err := os.ReadFile(m.lock.path)
	if err != nil || !bytes.Equal(current, m.lock.data) {
		return errors.New("skills lock changed; preview and retry removal")
	}
	for _, item := range m.Skills {
		if !unchanged(item.Path, item.dirInfo) || (item.ClaudeLink != "" && (!unchanged(item.ClaudeLink, item.linkInfo) || !sameDir(item.Path, item.ClaudeLink))) {
			return fmt.Errorf("%s changed; preview and retry removal", item.Name)
		}
	}

	type move struct{ original, staged, dir string }
	var moves []move
	stage := func(path string) error {
		dir, err := os.MkdirTemp(filepath.Dir(path), ".thinkthinking-remove-")
		if err != nil {
			return err
		}
		staged := filepath.Join(dir, filepath.Base(path))
		if err = os.Rename(path, staged); err != nil {
			_ = os.Remove(dir)
			return err
		}
		moves = append(moves, move{path, staged, dir})
		return nil
	}
	rollback := func(failure error) error {
		for _, move := range slices.Backward(moves) {
			if _, err := os.Lstat(move.original); !os.IsNotExist(err) {
				failure = errors.Join(failure, fmt.Errorf("could not restore %s; kept at %s", move.original, move.staged))
				continue
			}
			if err := os.Rename(move.staged, move.original); err != nil {
				failure = errors.Join(failure, fmt.Errorf("could not restore %s; kept at %s: %w", move.original, move.staged, err))
			} else {
				_ = os.Remove(move.dir)
			}
		}
		return failure
	}
	for _, item := range m.Skills {
		if item.ClaudeLink != "" {
			if err := stage(item.ClaudeLink); err != nil {
				return rollback(err)
			}
		}
		if err := stage(item.Path); err != nil {
			return rollback(err)
		}
	}
	if err := configfile.Commit([]*configfile.Change{{Path: m.lock.path, Before: m.lock.data, After: after}}, false); err != nil {
		return rollback(err)
	}
	release() // The installation and lock file now agree; clean private staging afterwards.
	var cleanup error
	for _, move := range moves {
		cleanup = errors.Join(cleanup, os.RemoveAll(move.dir))
	}
	return cleanup
}

// Reproduce skills@1.10.1's project content digest, conservatively refusing
// symlinks or special files. Global Git tree hashes are not content digests.
func skillHash(path string) (string, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return "", err
	}
	defer root.Close()
	var files []string
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"metadata.json", ".git", "__pycache__", "__pypackages__"}, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if d.Name() == "metadata.json" {
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("skill contains a link or special file")
		}
		files = append(files, name)
		return nil
	})
	if err != nil {
		return "", err
	}
	slices.Sort(files)
	hash := sha256.New()
	var remaining int64 = 128 << 20
	for _, name := range files {
		f, err := root.Open(name)
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(io.LimitReader(f, remaining+1))
		_ = f.Close()
		if err != nil {
			return "", err
		}
		remaining -= int64(len(data))
		if remaining < 0 {
			return "", errors.New("skill exceeds the verification limit")
		}
		if !bytes.Contains(data, []byte{0}) {
			data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", name, len(data))
		hash.Write(data)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
