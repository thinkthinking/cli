package tui

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func key(m *model, k rune) tea.Cmd { _, c := m.Update(tea.KeyPressMsg{Code: k}); return c }

// Drive only the operation; tests advance the animation clock explicitly.
func finish(m *model, cmd tea.Cmd) {
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]()
	}
	m.Update(msg)
}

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
	finish(m, cmd)
	if calls != 1 || !strings.Contains(m.View().Content, "thinkthinking test") {
		t.Fatal(m.View().Content)
	}
	key(m, tea.KeyEnter)
	if m.result != nil || len(m.stack) > 0 || m.title != "Start here" {
		t.Fatal("did not return home")
	}
}

func TestWeChatSettingsBelongToModule(t *testing.T) {
	var got []string
	m := newModel(t.Context(), "home", nil, true, func(_ context.Context, args []string) (string, error) {
		got = args
		return "saved", nil
	})
	if strings.Contains(m.View().Content, "Configuration") || len(m.items) != 6 {
		t.Fatal(m.View().Content)
	}
	key(m, tea.KeyEnter)
	for _, label := range []string{"Set default theme", "View settings", "Configuration paths", "Initialize configuration"} {
		if !strings.Contains(m.View().Content, label) {
			t.Fatal(m.View().Content)
		}
	}
	key(m, tea.KeyDown)
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	key(m, tea.KeyDown)
	finish(m, key(m, tea.KeyEnter))
	if !reflect.DeepEqual(got, []string{"config", "set", "wechat.default_theme", "minimal"}) {
		t.Fatal(got)
	}
}

func TestBrandAnimation(t *testing.T) {
	for _, plain := range []bool{false, true} {
		m := newModel(t.Context(), "home", nil, plain, nil)
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 17})
		if (m.Init() == nil) != plain {
			t.Fatal("intro should animate only in color mode")
		}
		for i := 0; i <= introFrames; i++ {
			view := m.View().Content
			if !strings.Contains(ansi.Strip(view), brand) || strings.Count(view, "\n") >= m.height {
				t.Fatalf("unexpected layout:\n%s", view)
			}
			for _, item := range m.items {
				if !strings.Contains(view, item.label) {
					t.Fatalf("animation hid menu item %q:\n%s", item.label, view)
				}
			}
			if i == introFrames || plain {
				if m.tickPending {
					t.Fatal("idle workspace kept animating")
				}
				break
			}
			m.Update(frameMsg{})
			if ansi.Strip(view) != ansi.Strip(m.View().Content) || (i == 5 && view == m.View().Content) {
				t.Fatalf("lighting should move without shifting text: %d", i)
			}
		}
	}
}

func TestActionDuringIntro(t *testing.T) {
	m := newModel(t.Context(), "home", nil, true, func(context.Context, []string) (string, error) { return "done", nil })
	m.Init()
	key(m, tea.KeyUp)
	cmd := key(m, tea.KeyEnter)
	first := m.View().Content
	if !strings.Contains(first, m.activity()) || m.nextFrame() != nil {
		t.Fatal("operation should reuse the pending intro tick")
	}
	if _, next := m.Update(frameMsg{}); next == nil || first == m.View().Content {
		t.Fatal("expected a moving activity indicator")
	}
	finish(m, cmd)
	if _, next := m.Update(frameMsg{}); next != nil || !strings.Contains(m.View().Content, "done") {
		t.Fatal("late tick interfered with result")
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
	finish(m, c)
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
		{"claude", false, []string{"claude", "switch", "zenmux"}},
		{"claude", true, []string{"claude", "refresh"}},
		{"claude-switch", false, []string{"claude", "switch", "zenmux"}},
		{"dsh", false, []string{"dsh", "switch", "zenmux"}},
		{"dsh", true, []string{"dsh", "refresh"}},
		{"dsh-switch", false, []string{"dsh", "switch", "zenmux"}},
		{"codex", true, []string{"codex", "refresh"}},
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
		finish(m, cmd)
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
	finish(m, c)
	if m.busy {
		t.Fatal("operation did not finish")
	}
}
