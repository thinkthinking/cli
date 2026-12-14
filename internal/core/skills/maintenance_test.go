package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func linkedProject(t *testing.T) (string, string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("creating the fixture symlink needs elevated permissions on some Windows machines")
	}
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "custom"))
	t.Chdir(project)
	path := filepath.Join(project, ".agents", "skills", "example")
	link := filepath.Join(project, ".claude", "skills", "example")
	lock := filepath.Join(project, "skills-lock.json")
	for dest, content := range map[string]string{
		filepath.Join(path, "SKILL.md"):                                   "---\nname: example\n---\n",
		filepath.Join(project, ".claude", "skills", "manual", "SKILL.md"): "manual task instructions",
	} {
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../../.agents/skills/example", link); err != nil {
		t.Fatal(err)
	}
	hash, err := skillHash(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"version":2,"other_metadata":{"keep":true},"skills":{"example":{"computedHash":"` + hash + `","sourceType":"github","source":"owner/repo","ref":"work/branch"},"not-installed":{"source":"other/repo"}}}`
	if err := os.WriteFile(lock, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	return path, link, lock
}

func TestInventoryMaintenance(t *testing.T) {
	path, link, lock := linkedProject(t)
	installed, err := ListInstalled(Project)
	if err != nil || len(installed.Skills) != 2 || installed.Skills[0].ClaudeState != "linked" || !installed.Skills[0].Tracked || installed.Skills[1].ClaudeState != "independent" || installed.Skills[1].Tracked {
		t.Fatalf("inventory: %+v, %v", installed, err)
	}
	update, err := PlanMaintenance(Project, []string{"example"}, true)
	if err != nil || len(update.Skills) != 1 || update.Skills[0].Source != "https://github.com/owner/repo#work%2Fbranch" {
		t.Fatalf("update plan: %+v, %v", update, err)
	}
	if _, err := PlanMaintenance(Project, []string{"manual"}, false); err == nil {
		t.Fatal("an untracked Claude skill should not be eligible for removal")
	}
	err = os.WriteFile(lock+".lock", nil, 0600)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanMaintenance(Project, []string{"example"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Remove(); err == nil || !sameDir(path, link) {
		t.Fatalf("must not touch skills while another lock is held: %v", err)
	}
	if err := os.Remove(lock + ".lock"); err != nil {
		t.Fatal(err)
	}
	if err := plan.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, link} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("still installed: %s", p)
		}
	}
	if data, err := os.ReadFile(lock); err != nil || strings.Contains(string(data), `"example"`) || !strings.Contains(string(data), `"not-installed"`) || !strings.Contains(string(data), `"other_metadata"`) || !json.Valid(data) {
		t.Fatalf("removed the wrong lock data: %s, %v", data, err)
	}
	installed, err = ListInstalled(Project)
	if err != nil || len(installed.Skills) != 1 || installed.Skills[0].Name != "manual" {
		t.Fatalf("removed untracked skill: %+v, %v", installed, err)
	}
}

func TestMaintenanceRejectsLocalEditsAndConflicts(t *testing.T) {
	path, link, _ := linkedProject(t)
	if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("local edits"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, updating := range []bool{false, true} {
		if _, err := PlanMaintenance(Project, []string{"example"}, updating); err == nil || !strings.Contains(err.Error(), "local changes") {
			t.Fatalf("a modified skill was accepted: %v", err)
		}
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(link, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"example", "../example", "*", "a--b"} {
		if _, err := PlanMaintenance(Project, []string{name}, false); err == nil {
			t.Fatalf("accepted unsafe or conflicting skill %q", name)
		}
	}
}

func TestRemoveRechecksPlan(t *testing.T) {
	path, link, lock := linkedProject(t)
	plan, err := PlanMaintenance(Project, []string{"example"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, []byte(`{"version":2,"skills":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := plan.Remove(); err == nil || !sameDir(path, link) {
		t.Fatalf("changed lock did not stop removal: %v", err)
	}
}

func TestMaintenanceRefusesStoreOutsideScope(t *testing.T) {
	path, _, _ := linkedProject(t)
	store := filepath.Dir(path)
	outside := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Rename(store, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, store); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanMaintenance(Project, []string{"example"}, false); err == nil || !strings.Contains(err.Error(), "outside its scope") {
		t.Fatalf("an out-of-scope store was accepted: %v", err)
	}
}
