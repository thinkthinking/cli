// Package tui implements the keyboard-driven workspace. User input is passed
// as arguments, never evaluated by a shell.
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
	"github.com/thinkthinking/cli/internal/core/output"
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
	logo        string
	items       []item
	cursor      int
	fields      []field
	values      []string
	edit        textinput.Model
	step        int
	validation  string
	picker      *skillPicker
	review      *skillReview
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
	status                string
	progress              string
	home, tickPending     bool
	frame, pulse          int
	result                *outcome
	offset, width, height int
	noColor               bool
	extra                 []string
}

func Run(ctx context.Context, in io.Reader, out io.Writer, entry string, extra []string, noColor bool, run Runner) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	m := newModel(ctx, entry, extra, noColor, run)
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out)}
	if noColor {
		opts = append(opts, tea.WithColorProfile(colorprofile.ASCII))
	}
	_, err := tea.NewProgram(m, opts...).Run()
	return err
}
func newModel(ctx context.Context, entry string, extra []string, noColor bool, run Runner) *model {
	m := &model{ctx: ctx, run: run, width: 80, height: 24, noColor: noColor, extra: extra, home: entry == "home"}
	m.start = m.section(entry)
	m.page = m.start
	return m
}
func (m *model) Init() tea.Cmd {
	if m.showLogo() && !m.noColor {
		return m.nextFrame()
	}
	m.frame = introFrames
	if m.picker != nil {
		return m.loadSkills()
	}
	return nil
}
func (m *model) push(p page) tea.Cmd {
	m.stack = append(m.stack, m.page)
	m.page = p
	if p.picker != nil {
		return m.loadSkills()
	}
	if len(p.fields) > 0 {
		return m.focus()
	}
	return m.pulseFocus()
}
func (m *model) back() tea.Cmd {
	n := len(m.stack)
	if n == 0 {
		return tea.Quit
	}
	m.page = m.stack[n-1]
	m.stack = m.stack[:n-1]
	return m.pulseFocus()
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
	run := m.run
	return m.work("Working…", func(ctx context.Context) tea.Msg {
		txt, err := run(ctx, args)
		return outcome{txt, err}
	})
}
func (m *model) work(status string, fn func(context.Context) tea.Msg) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	m.busy = true
	m.status = status
	m.progress = ""
	m.frame = 0
	return tea.Batch(func() tea.Msg { return fn(ctx) }, m.nextFrame())
}
func (m *model) endWork() {
	m.cancel()
	m.cancel = nil
	m.busy, m.stopping = false, false
	m.frame = introFrames
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case frameMsg:
		m.tickPending = false
		m.pulse = max(0, m.pulse-1)
		m.frame++
		if m.busy || m.pulse > 0 || (m.showLogo() && m.frame < introFrames) {
			return m, m.nextFrame()
		}
		m.frame = introFrames
		return m, nil
	case tea.WindowSizeMsg:
		m.width = max(1, v.Width)
		m.height = max(1, v.Height)
		if len(m.fields) > 0 {
			m.edit.SetWidth(max(4, m.width-8))
		}
		return m, nil
	case skillStep:
		stopped := m.stopping
		m.endWork()
		return m, v(m, stopped)
	case outcome:
		if m.stopping && v.err != nil {
			v.err = context.Canceled
		}
		m.endWork()
		return m, m.showResult(v)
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
		if m.picker != nil {
			return m, m.skillKey(k)
		}
		if m.review != nil {
			return m, m.reviewKey(k)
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
			return m, m.pulseFocus()
		case "down", "j":
			m.cursor = (m.cursor + 1) % len(m.items)
			return m, m.pulseFocus()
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
func (m *model) View() tea.View {
	var b strings.Builder
	line := func(s string) { fmt.Fprintln(&b, ansi.Truncate(s, max(1, m.width-1), "…")) }
	header := m.header()
	for _, row := range header {
		line(row)
	}
	line("")
	line("  " + m.heading())
	footer := "↑/↓ select   enter open   esc back   q quit"
	switch {
	case m.busy:
		line("")
		status := m.status
		if m.stopping {
			status = "Cancelling…"
		}
		line("  " + m.activity() + " " + status)
		if m.progress != "" && m.review != nil {
			line("")
			line("  " + m.progress)
			line("  " + m.dim(output.Printable(m.review.dirs.Path)))
		}
		footer = "esc / ctrl+c cancel operation"
	case m.result != nil:
		line("  " + m.resultStatus())
		line("")
		lines := m.resultLines()
		off := min(m.offset, max(0, len(lines)-m.bodyRows()))
		for _, s := range lines[off:min(len(lines), off+m.bodyRows())] {
			line("  " + m.detail(s))
		}
		footer = "↑/↓ scroll   enter return   q quit"
	case m.picker != nil:
		footer = m.viewSkills(line)
	case m.review != nil:
		footer = m.viewReview(line)
	case len(m.fields) > 0:
		if strings.Contains(m.note, "replaced") {
			line("  " + m.paint(amber, m.note))
		} else {
			line("  " + m.dim(m.note))
		}
		line("")
		line("  " + m.accent(fmt.Sprintf("%d of %d", m.step+1, len(m.fields))) + " · " + m.fields[m.step].label)
		line("  " + m.edit.View())
		if m.validation != "" {
			line("  " + m.paint(coral, m.validation))
		}
		footer = "enter continue   esc back   ctrl+c quit"
	default:
		notes := strings.Split(ansi.Wrap(m.note, max(1, m.width-4), ""), "\n")
		for _, s := range notes {
			switch {
			case strings.HasPrefix(m.note, "Warning:") || strings.Contains(m.note, "immediately") || strings.HasSuffix(m.title, "?"):
				line("  " + m.paint(amber, s))
			case m.title == "Choose installation scope":
				line("  " + m.detail(s))
			default:
				line("  " + m.dim(s))
			}
		}
		rows := m.height - len(header) - len(notes) - 7
		if rows < len(m.items) {
			rows = max(1, rows+1) // Trade the spacer for another visible item on short terminals.
		} else {
			line("")
		}
		first := max(0, m.cursor-rows+1)
		for i := first; i < min(len(m.items), first+rows); i++ {
			if i > first && rows >= 2*len(m.items)-1 {
				line("")
			}
			suffix := ""
			if i == m.cursor && !m.noColor {
				suffix = "→"
			}
			line(m.row(m.items[i].label, m.icon(m.items[i].label), suffix, i == m.cursor))
		}
		line("")
		line("  " + m.dim(m.items[m.cursor].hint))
	}
	line("")
	line("  " + m.keys(footer))
	v := tea.NewView(strings.TrimSuffix(b.String(), "\n"))
	v.AltScreen = true
	return v
}
