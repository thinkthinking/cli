package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/thinkthinking/cli/internal/core/skills"
)

func TestFocusAndStatusFeedback(t *testing.T) {
	m := newModel(t.Context(), "skills", nil, false, nil)
	if !strings.Contains(m.row("Example", "●", "", false), fg(green)+"●") {
		t.Fatal("selected marker not green")
	}
	m.pulseFocus()
	first := m.row("Example", "○", "", true)
	for range 5 {
		m.Update(frameMsg{})
	}
	last := m.row("Example", "○", "", true)
	if first == last || ansi.Strip(first) != ansi.Strip(last) || m.tickPending {
		t.Fatal("focus should ease without moving the label")
	}
	m.showResult(outcome{text: "ok"})
	first = m.resultStatus()
	for range 5 {
		m.Update(frameMsg{})
	}
	if first == m.resultStatus() || !strings.Contains(m.resultStatus(), "✓  Done") || m.tickPending {
		t.Fatal("completion effect failed to settle")
	}
	m.result = nil
	m.page = page{review: &skillReview{plan: skills.Plan{Targets: []skills.Target{{Entry: skills.Entry{Name: "bundle", Bundle: true}, Members: []string{"example-child"}}}}}}
	key(m, tea.KeyTab)
	if !strings.Contains(m.View().Content, "example-child") {
		t.Fatal("cannot review bundle")
	}
}

func TestSkillsSelectionAndReview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(path, []byte(`{"groups":[{"name":"UI Design","skills":[{"name":"vibe-writing","source":"org/repo"},{"name":"example","source":"org/repo"}]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("THINKTHINKING_SKILLS_CATALOG", path)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	m := newModel(t.Context(), "home", nil, true, nil)
	key(m, tea.KeyUp)
	key(m, tea.KeyUp)
	finish(m, key(m, tea.KeyEnter))
	if m.picker == nil || len(m.picker.selected()) != 2 || !strings.Contains(m.View().Content, "UI Design") || !strings.Contains(m.View().Content, "●") {
		t.Fatal(m.View().Content)
	}
	key(m, 'a')
	key(m, tea.KeyEnter)
	if m.validation == "" || m.busy {
		t.Fatal("empty selection accepted")
	}
	key(m, tea.KeySpace)
	if len(m.picker.selected()) != 1 {
		t.Fatal(m.View().Content)
	}
	t.Setenv("THINKTHINKING_SKILLS_CATALOG", filepath.Join(home, "missing"))
	finish(m, key(m, tea.KeyEnter))
	if !strings.Contains(m.note, filepath.Join(home, ".agents", "skills")) || !strings.Contains(m.note, "Current project") {
		t.Fatal(m.View().Content)
	}
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	if m.busy || m.review == nil || m.review.scope != "global" || m.review.plan.Count != 1 || m.review.plan.Targets[0].Name != "vibe-writing" {
		t.Fatal(m.View().Content)
	}
	if !strings.Contains(m.View().Content, "Claude Code symlinks:") || m.review.dirs.ClaudePath != filepath.Join(home, ".claude", "skills") {
		t.Fatal(m.View().Content)
	}
	key(m, tea.KeyEsc)
	key(m, tea.KeyEsc)
	if len(m.picker.selected()) != 1 {
		t.Fatal("lost selection on back")
	}
	key(m, tea.KeyEsc)
	if _, err := os.Stat(filepath.Join(home, ".agents")); !os.IsNotExist(err) {
		t.Fatal("review performed a write")
	}
}
