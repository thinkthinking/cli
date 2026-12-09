// Package tui implements the keyboard-driven workspace. Its only backend is a
// typed callback: user input is passed as arguments, never evaluated by a shell.
package tui

import (
	"context"
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

type Runner func(context.Context, []string) (string, error)
type action func(*model) tea.Cmd
type item struct {
	label, hint  string
	selectAction action
}
type field struct{ label, placeholder string }
type page struct {
	title, note string
	items       []item
	cursor      int
	fields      []field
	values      []string
	edit        textinput.Model
	step        int
	validation  string
	submit      func(*model, []string) tea.Cmd
}
type outcome struct {
	text string
	err  error
}
type model struct {
	page
	stack                 []page
	start                 page
	ctx                   context.Context
	run                   Runner
	cancel                context.CancelFunc
	busy, stopping        bool
	result                *outcome
	offset, width, height int
	noColor, dry          bool
	extra                 []string
}

func Run(ctx context.Context, in io.Reader, out io.Writer, entry string, extra []string, dry, noColor bool, run Runner) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	m := newModel(ctx, entry, extra, dry, noColor, run)
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out)}
	if noColor {
		opts = append(opts, tea.WithColorProfile(colorprofile.ASCII))
	}
	_, err := tea.NewProgram(m, opts...).Run()
	return err
}
func newModel(ctx context.Context, entry string, extra []string, dry, noColor bool, run Runner) *model {
	m := &model{ctx: ctx, run: run, width: 80, height: 24, dry: dry, noColor: noColor, extra: extra}
	m.start = m.section(entry)
	m.page = m.start
	return m
}
func (*model) Init() tea.Cmd { return nil }
func (m *model) push(p page) tea.Cmd {
	m.stack = append(m.stack, m.page)
	m.page = p
	if len(p.fields) > 0 {
		return m.focus()
	}
	return nil
}
func (m *model) back() tea.Cmd {
	n := len(m.stack)
	if n == 0 {
		return tea.Quit
	}
	m.page = m.stack[n-1]
	m.stack = m.stack[:n-1]
	return nil
}
func (m *model) focus() tea.Cmd {
	e := textinput.New()
	e.Prompt = "› "
	e.CharLimit = 4096
	e.SetWidth(max(4, m.width-8))
	e.SetVirtualCursor(true)
	e.Placeholder = m.fields[m.step].placeholder
	e.SetValue(m.values[m.step])
	m.edit = e
	return m.edit.Focus()
}
func (m *model) begin(args []string) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	m.busy = true
	run := m.run
	return func() tea.Msg { txt, err := run(ctx, args); return outcome{txt, err} }
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(1, v.Width)
		m.height = max(1, v.Height)
		if len(m.fields) > 0 {
			m.edit.SetWidth(max(4, m.width-8))
		}
		return m, nil
	case outcome:
		m.cancel()
		m.cancel = nil
		m.busy = false
		m.stopping = false
		m.result = &v
		m.offset = 0
		return m, nil
	case tea.KeyPressMsg:
		k := v.String()
		if m.busy {
			if k == "ctrl+c" || k == "esc" {
				m.cancel()
				m.stopping = true
			}
			return m, nil
		}
		if k == "ctrl+c" {
			return m, tea.Quit
		}
		if m.result != nil {
			switch k {
			case "q":
				return m, tea.Quit
			case "enter", "esc":
				m.result = nil
				m.stack = nil
				m.page = m.start
			case "up", "k":
				m.offset = max(0, m.offset-1)
			case "down", "j":
				m.offset = min(m.maxOffset(), m.offset+1)
			case "pgdown":
				m.offset = min(m.maxOffset(), m.offset+m.bodyRows())
			case "pgup":
				m.offset = max(0, m.offset-m.bodyRows())
			}
			return m, nil
		}
		if len(m.fields) > 0 {
			switch k {
			case "enter":
				val := strings.TrimSpace(m.edit.Value())
				if val == "" {
					m.validation = "A value is required."
					return m, nil
				}
				m.validation = ""
				m.values[m.step] = val
				if m.step+1 == len(m.fields) {
					return m, m.submit(m, m.values)
				}
				m.step++
				return m, m.focus()
			case "esc":
				m.validation = ""
				if m.step == 0 {
					return m, m.back()
				}
				m.values[m.step] = m.edit.Value()
				m.step--
				return m, m.focus()
			}
			break
		}
		switch k {
		case "up", "k":
			m.cursor = (m.cursor + len(m.items) - 1) % len(m.items)
		case "down", "j":
			m.cursor = (m.cursor + 1) % len(m.items)
		case "enter":
			return m, m.items[m.cursor].selectAction(m)
		case "esc", "left", "backspace":
			return m, m.back()
		case "q":
			return m, tea.Quit
		}
		return m, nil
	}
	if !m.busy && m.result == nil && len(m.fields) > 0 {
		var cmd tea.Cmd
		m.edit, cmd = m.edit.Update(msg)
		return m, cmd
	}
	return m, nil
}
func (m *model) bodyRows() int { return max(1, m.height-8) }
func (m *model) resultLines() []string {
	return strings.Split(ansi.Hardwrap(strings.TrimRight(m.result.text, "\n"), max(1, m.width-4), true), "\n")
}
func (m *model) maxOffset() int { return max(0, len(m.resultLines())-m.bodyRows()) }
func (m *model) accent(s string) string {
	if m.noColor {
		return s
	}
	return "\x1b[1;36m" + s + "\x1b[0m"
}
func (m *model) View() tea.View {
	var b strings.Builder
	line := func(s string) { fmt.Fprintln(&b, ansi.Truncate(s, max(1, m.width-1), "…")) }
	line(m.accent("  THINKTHINKING") + "   /   Workspace")
	line("")
	line("  " + m.title)
	footer := "↑/↓ select   enter open   esc back   q quit"
	switch {
	case m.busy:
		line("")
		if m.stopping {
			line("  Cancelling…")
		} else {
			line("  Working…")
		}
		footer = "esc / ctrl+c cancel operation"
	case m.result != nil:
		if m.result.err != nil {
			line("  Action failed")
		} else {
			line("  Done")
		}
		line("")
		lines := m.resultLines()
		off := min(m.offset, max(0, len(lines)-m.bodyRows()))
		for _, s := range lines[off:min(len(lines), off+m.bodyRows())] {
			line("  " + s)
		}
		footer = "↑/↓ scroll   enter return   q quit"
	case len(m.fields) > 0:
		line("  " + m.note)
		line("")
		line(fmt.Sprintf("  %d of %d · %s", m.step+1, len(m.fields), m.fields[m.step].label))
		line("  " + m.edit.View())
		if m.validation != "" {
			line("  " + m.validation)
		}
		footer = "enter continue   esc back   ctrl+c quit"
	default:
		for _, s := range strings.Split(ansi.Wrap(m.note, max(1, m.width-4), ""), "\n") {
			line("  " + s)
		}
		line("")
		rows := max(1, m.height-9)
		first := max(0, m.cursor-rows+1)
		for i := first; i < min(len(m.items), first+rows); i++ {
			s := "    " + m.items[i].label
			if i == m.cursor {
				s = m.accent("  › " + m.items[i].label)
			}
			line(s)
		}
		line("")
		line("  " + m.items[m.cursor].hint)
	}
	line("")
	line("  " + footer)
	v := tea.NewView(strings.TrimSuffix(b.String(), "\n"))
	v.AltScreen = true
	return v
}
