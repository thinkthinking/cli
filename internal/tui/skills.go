package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/core/skills"
)

// Background work returns a transition to run on Bubble Tea's update thread.
type skillStep func(*model, bool) tea.Cmd
type skillPicker struct {
	catalog skills.Catalog
	choices []skills.Entry
	checked []bool
}

func (m *model) loadSkills() tea.Cmd {
	return m.work("Loading skills catalog…", func(ctx context.Context) tea.Msg {
		catalog, err := skills.Load(ctx)
		return skillStep(func(m *model, stopped bool) tea.Cmd {
			if stopped {
				return m.back()
			}
			if err != nil {
				m.validation = output.Printable(err.Error())
				return nil
			}
			p := &skillPicker{catalog: catalog}
			for _, g := range catalog.Groups {
				for _, e := range g.Skills {
					p.choices = append(p.choices, e)
					p.checked = append(p.checked, true)
				}
			}
			m.picker, m.cursor, m.validation = p, 0, ""
			if len(m.stack) == 0 {
				m.start = m.page
			}
			return m.pulseFocus()
		})
	})
}

func (p *skillPicker) selected() []string {
	var names []string
	for i, e := range p.choices {
		if p.checked[i] {
			names = append(names, e.Name)
		}
	}
	return names
}

func (m *model) skillKey(k string) tea.Cmd {
	switch k {
	case "q":
		return tea.Quit
	case "esc", "left", "backspace":
		return m.back()
	case "r":
		return m.loadSkills()
	}
	p := m.picker
	n := len(p.choices)
	if n == 0 {
		return nil
	}
	m.validation = ""
	switch k {
	case "up", "k":
		m.cursor = (m.cursor + n - 1) % n
	case "down", "j":
		m.cursor = (m.cursor + 1) % n
	case "space", " ":
		p.checked[m.cursor] = !p.checked[m.cursor]
	case "a":
		selectAll := len(p.selected()) != n
		for i := range p.checked {
			p.checked[i] = selectAll
		}
	case "enter":
		names := p.selected()
		if len(names) == 0 {
			m.validation = "Select at least one skill."
			return nil
		}
		return m.work("Checking selected skills and bundles…", func(ctx context.Context) tea.Msg {
			plan, err := p.catalog.Prepare(ctx, names)
			return skillStep(func(m *model, stopped bool) tea.Cmd {
				if stopped {
					return nil
				}
				if err != nil {
					m.validation = output.Printable(err.Error())
					return nil
				}
				return m.chooseScope(plan)
			})
		})
	default:
		return nil
	}
	return m.pulseFocus()
}

func (m *model) viewSkills(line func(string)) string {
	p := m.picker
	if len(p.choices) == 0 {
		line("  " + m.paint(coral, m.validation))
		return "r reload   esc back   q quit"
	}
	origin := m.dim(p.catalog.Origin)
	if strings.HasPrefix(p.catalog.Origin, "Bundled") {
		origin = m.paint(amber, p.catalog.Origin)
	}
	line("  " + m.paint(green, fmt.Sprintf("%d/%d selected", len(p.selected()), len(p.choices))) + m.dim("   ·   ") + origin)
	line("")
	var rows []string
	idx, current := 0, 0
	for _, g := range p.catalog.Groups {
		if idx > 0 && m.height >= 25 {
			rows = append(rows, "")
		}
		rows = append(rows, "  "+m.paint(iris, g.Name)+m.dim(fmt.Sprintf("  %02d", len(g.Skills))))
		for _, e := range g.Skills {
			mark := "○"
			if p.checked[idx] {
				mark = "●"
			}
			suffix := ""
			if e.Bundle {
				suffix = "bundle"
			}
			if idx == m.cursor {
				current = len(rows)
			}
			rows = append(rows, m.row(e.Name, mark, suffix, idx == m.cursor))
			idx++
		}
	}
	limit := max(1, m.height-9)
	first := max(0, current-limit+1)
	for _, row := range rows[first:min(len(rows), first+limit)] {
		line(row)
	}
	line("")
	if m.validation != "" {
		line("  " + m.paint(coral, m.validation))
	} else {
		line("  " + m.dim("Source   ") + p.choices[m.cursor].Source)
	}
	if m.width < 74 {
		return "space toggle   a all   enter next   esc back"
	}
	return "↑/↓ move   space toggle   a all/none   enter next   r reload   esc back"
}

func (m *model) chooseScope(plan skills.Plan) tea.Cmd {
	note := fmt.Sprintf("%d skills from %d selections. Review before installing.", plan.Count, len(plan.Targets))
	var items []item
	for _, scope := range []string{skills.Project, skills.Global} {
		dirs, err := skills.Destination(scope)
		if err != nil {
			m.validation = output.Printable(err.Error())
			return nil
		}
		label, hint := "Current project", "Only in the current working directory."
		if scope == skills.Global {
			label, hint = "Global", "Available across projects for your user account."
		}
		note += "\n" + label + ": " + output.Printable(dirs.Path)
		items = append(items, item{label, hint, func(m *model) tea.Cmd {
			return m.push(page{title: "Review installation", review: &skillReview{plan: plan, scope: scope, dirs: dirs}})
		}})
	}
	return m.push(menu("Choose installation scope", note, items...))
}

type skillReview struct {
	plan     skills.Plan
	scope    string
	dirs     skills.Destinations
	expanded bool
}

func skillPaths(d skills.Destinations) string {
	return "Universal: " + output.Printable(d.Path) + "\nClaude Code symlinks: " + output.Printable(d.ClaudePath)
}

func (m *model) reviewRows() []string {
	r := m.review
	var text strings.Builder
	fmt.Fprintf(&text, "%s\n%s\n%s\n\n", m.accent(fmt.Sprintf("%d skills · %s", r.plan.Count, r.scope)), skillPaths(r.dirs), m.paint(amber, "Only install trusted sources. Existing skills may be replaced."))
	for _, t := range r.plan.Targets {
		name := t.Name
		if t.Bundle {
			name += fmt.Sprintf(" (%d skills)", len(t.Members))
		}
		fmt.Fprintf(&text, "%s  %s\n", name, m.dim("←  "+t.Source))
		if t.Bundle && r.expanded {
			for _, member := range t.Members {
				fmt.Fprintln(&text, "  "+m.paint(green, "●")+"  "+member)
			}
		}
	}
	if len(r.plan.Skipped) > 0 {
		fmt.Fprintln(&text, m.paint(amber, "Skipped duplicates: "+strings.Join(r.plan.Skipped, ", ")))
	}
	return strings.Split(ansi.Hardwrap(text.String(), max(1, m.width-4), true), "\n")
}

func (m *model) viewReview(line func(string)) string {
	rows := m.reviewRows()
	limit := max(1, m.height-5)
	start := min(m.cursor, max(0, len(rows)-limit))
	for _, row := range rows[start:min(start+limit, len(rows))] {
		line("  " + row)
	}
	for _, t := range m.review.plan.Targets {
		if t.Bundle {
			return "enter install   esc back   tab bundle details   ↑/↓ scroll"
		}
	}
	return "enter install   esc back   ↑/↓ scroll   q quit"
}

func (m *model) reviewKey(k string) tea.Cmd {
	switch k {
	case "q":
		return tea.Quit
	case "esc", "left", "backspace":
		return m.back()
	case "tab":
		m.review.expanded = !m.review.expanded
		m.cursor = 0
	case "up", "k", "down", "j", "pgup", "pgdown":
		height := max(1, m.height-5)
		delta := 1
		if k == "pgup" || k == "pgdown" {
			delta = height
		}
		if k == "up" || k == "k" || k == "pgup" {
			delta = -delta
		}
		m.cursor = max(0, min(m.cursor+delta, len(m.reviewRows())-height))
	case "enter":
		r := m.review
		report, err := r.plan.Start(r.scope)
		if err != nil {
			return m.showResult(outcome{output.Printable(err.Error()), err})
		}
		return m.installTarget(report, 0)
	}
	return nil
}

func (m *model) installTarget(report *skills.Report, i int) tea.Cmd {
	targets := m.review.plan.Targets
	target := targets[i]
	cmd := m.work(fmt.Sprintf("Installing %d/%d  ·  %s", i+1, len(targets), target.Name), func(ctx context.Context) tea.Msg {
		report.Run(ctx, target)
		return skillStep(func(m *model, stopped bool) tea.Cmd {
			if !stopped && i+1 < len(targets) {
				return m.installTarget(report, i+1)
			}
			var err error
			text := fmt.Sprintf("Installed %d of %d skills\n%s\n", len(report.Installed), m.review.plan.Count, skillPaths(report.Destinations))
			if len(report.Skipped) > 0 {
				text += "Skipped duplicates: " + strings.Join(report.Skipped, ", ") + "\n"
			}
			if len(report.Failed) > 0 {
				err = errors.New("installation incomplete")
				text += "\nFailed:\n" + strings.Join(report.Failed, "\n") + "\n"
			}
			if stopped {
				err = context.Canceled
				text += "Cancelled. Completed installations were kept.\n"
			}
			if len(report.Installed) > 0 {
				text += "\n●  " + strings.Join(report.Installed, "\n●  ")
			}
			return m.showResult(outcome{text, err})
		})
	})
	m.progress = m.meter(i, len(targets)) + m.dim("  sources processed")
	return cmd
}
