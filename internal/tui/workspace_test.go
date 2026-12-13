package tui

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func key(m *model, k rune) tea.Cmd { _, c := m.Update(tea.KeyPressMsg{Code: k}); return c }
func TestWorkspaceNavigation(t *testing.T) {
	calls := 0
	m := newModel(context.Background(), "home", nil, true, func(_ context.Context, args []string) (string, error) {
		calls++
		if !reflect.DeepEqual(args, []string{"--version"}) {
			t.Fatalf("unexpected args %v", args)
		}
		return "thinkthinking test\n", nil
	})
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	if m.title != "Codex providers" {
		t.Fatal(m.title)
	}
	key(m, tea.KeyEsc)
	key(m, tea.KeyUp)
	key(m, tea.KeyUp)
	cmd := key(m, tea.KeyEnter)
	if !m.busy || calls != 0 {
		t.Fatal("expected pending command")
	}
	m.Update(cmd())
	if calls != 1 || !strings.Contains(m.View().Content, "thinkthinking test") {
		t.Fatal(m.View().Content)
	}
	key(m, tea.KeyEnter)
	if m.result != nil || len(m.stack) > 0 || m.title != "Start here" {
		t.Fatal("did not return home")
	}
}
func TestDraftExplicitConfirmation(t *testing.T) {
	var got []string
	m := newModel(context.Background(), "wechat", nil, true, func(_ context.Context, args []string) (string, error) {
		got = args
		return "no credentials", errors.New("missing")
	})
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	key(m, tea.KeyEnter)
	if m.validation == "" {
		t.Fatal("empty field accepted")
	}
	values := []string{"-my article.md", "A quick 测试", "Quinn", "cover image.jpg"}
	for _, v := range values {
		m.Update(tea.PasteMsg{Content: v})
		key(m, tea.KeyEnter)
	}
	if m.title != "Create this draft?" || m.items[m.cursor].label != "Back to editing" || got != nil {
		t.Fatal(m.View().Content)
	}
	key(m, tea.KeyEnter)
	if m.edit.Value() != values[3] {
		t.Fatal("lost form input on back")
	}
	key(m, tea.KeyEnter)
	key(m, tea.KeyDown)
	c := key(m, tea.KeyEnter)
	m.Update(c())
	if !reflect.DeepEqual(got, []string{"draft", "--title=A quick 测试", "--author=Quinn", "--cover=cover image.jpg", "--", "-my article.md"}) || !strings.Contains(m.View().Content, "Action failed") {
		t.Fatalf("args %v; %s", got, m.View().Content)
	}
}
func TestProviderActionsRunImmediately(t *testing.T) {
	for _, tc := range []struct {
		entry  string
		second bool
		want   []string
	}{
		{"dsh", false, []string{"dsh", "switch", "zenmux"}},
		{"dsh", true, []string{"dsh", "refresh", "zenmux"}},
		{"dsh-switch", false, []string{"dsh", "switch", "zenmux"}},
		{"dsh-refresh", false, []string{"dsh", "refresh", "zenmux"}},
		{"codex", true, []string{"codex", "refresh", "zenmux"}},
		{"refresh", false, []string{"codex", "refresh", "zenmux"}},
		{"switch", false, []string{"codex", "switch", "openai"}},
		{"switch", true, []string{"codex", "switch", "zenmux"}},
	} {
		var got []string
		m := newModel(t.Context(), tc.entry, nil, true, func(_ context.Context, args []string) (string, error) {
			got = args
			return "done", nil
		})
		if tc.second {
			key(m, tea.KeyDown)
		}
		cmd := key(m, tea.KeyEnter)
		if cmd == nil || !m.busy {
			t.Fatalf("%v did not start on Enter", tc.want)
		}
		m.Update(cmd())
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("got %v, want %v", got, tc.want)
		}
	}
}

func TestCodexCancellation(t *testing.T) {
	m := newModel(t.Context(), "switch", nil, true, func(ctx context.Context, args []string) (string, error) {
		if ctx.Err() == nil {
			t.Fatal("operation not cancelled")
		}
		return "cancelled", ctx.Err()
	})
	c := key(m, tea.KeyEnter)
	key(m, tea.KeyEsc)
	if !m.stopping || !m.busy {
		t.Fatal("left active operation")
	}
	m.Update(c())
	if m.busy {
		t.Fatal("operation did not finish")
	}
}
