package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestFullBrandLayout(t *testing.T) {
	m := newModel(t.Context(), "home", nil, false, nil)
	for i := 0; i <= introFrames; i++ {
		m.frame = i
		m.noColor = false
		color := strings.Join(m.header(), "\n")
		m.noColor = true
		rows := m.header()
		if len(rows) != 4 || !strings.Contains(m.View().Content, "thinkthinking") {
			t.Fatalf("missing full name in frame %d: %q", i, rows)
		}
		for row, got := range rows {
			want := "  "
			for _, letter := range "thinkthinking" {
				want += glyphs[letter][row]
			}
			if got != strings.TrimRight(want, " ") {
				t.Fatalf("incomplete wordmark in frame %d", i)
			}
		}
		if !strings.Contains(color, "\x1b[38;2;") || ansi.Strip(color) != strings.Join(rows, "\n") {
			t.Fatalf("color changed the signature in frame %d", i)
		}
	}
}

func TestCompactBrand(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 20, Height: 24}, {Width: 80, Height: 14}} {
		m := newModel(t.Context(), "home", nil, true, nil)
		m.Update(size)
		rows := m.header()
		if len(rows) != 1 || !strings.Contains(rows[0], brand) || ansi.StringWidth(rows[0]) >= size.Width || m.Init() != nil {
			t.Fatalf("expected static, compact header at %v: %q", size, rows)
		}
	}
}

func TestLeaveDuringIntro(t *testing.T) {
	m := newModel(t.Context(), "home", nil, false, nil)
	m.Init()
	key(m, tea.KeyEnter)
	for range 5 {
		m.Update(frameMsg{})
	}
	if m.tickPending || m.showLogo() || !m.showMark() {
		t.Fatal("subpage kept the intro alive")
	}
	key(m, tea.KeyEsc)
	if m.frame != introFrames || len(m.header()) != 4 {
		t.Fatal("expected a finished signature on return")
	}
}
