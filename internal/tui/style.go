package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Use terminal foreground for ordinary text. Only the active row owns its
// background, so the rest of the workspace follows the user's theme.
const (
	mint  = "68;211;180"
	green = "54;211;143"
	iris  = "145;148;235"
	gray  = "131;147;169"
	white = "229;243;248"
	coral = "234;130;117"
	amber = "231;170;82"
	reset = "\x1b[0m"
)

func fg(rgb string) string { return "\x1b[38;2;" + rgb + "m" }
func (m *model) paint(rgb, text string) string {
	if m.noColor {
		return text
	}
	return fg(rgb) + text + reset
}

func (m *model) accent(s string) string { return m.paint(mint, s) }
func (m *model) dim(s string) string    { return m.paint(gray, s) }

// Five eased frames settle the focus ring without ever delaying input. The
// shared clock stops at rest, including when keys arrive faster than ticks.
func (m *model) pulseFocus() tea.Cmd {
	if m.noColor {
		return nil
	}
	m.pulse = 5
	return m.nextFrame()
}

func (m *model) row(label, marker, suffix string, focused bool) string {
	markColor := gray
	if tint, ok := tints[marker]; ok {
		markColor = tint
	}
	if marker != "" {
		marker += "  "
	}
	width := max(1, min(65, m.width-5))
	if ansi.StringWidth(label+marker+suffix)+6 > width {
		suffix = ""
	}
	gap := max(0, width-4-ansi.StringWidth(marker+label+suffix))
	if !focused || m.noColor {
		prefix := "     "
		if focused {
			prefix = "  ›  "
		}
		if suffix != "" {
			suffix = strings.Repeat(" ", gap) + m.dim(suffix)
		}
		return prefix + m.paint(markColor, marker) + label + suffix
	}
	boost := m.pulse * m.pulse
	bg := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", 22+boost/2, 43+boost, 54+boost)
	if m.pulse > 2 {
		markColor = white
	}
	return "  " + bg + fg(mint) + "▎  " + fg(markColor) + marker + fg(white) + "\x1b[1m" + label + "\x1b[22m" + strings.Repeat(" ", gap) + fg(mint) + suffix + " " + reset
}

func (m *model) keys(s string) string {
	if m.noColor {
		return s
	}
	parts := strings.Split(s, "   ")
	for i, part := range parts {
		key, desc, _ := strings.Cut(part, " ")
		parts[i] = m.paint(iris, key) + m.dim(" "+desc)
	}
	return strings.Join(parts, "   ")
}

func (m *model) meter(done, total int) string {
	w := max(4, min(32, m.width-15))
	n := w * done / total
	return m.paint(green, strings.Repeat("━", n)) + m.dim(strings.Repeat("─", w-n)) + fmt.Sprintf("  %d/%d", done, total)
}

func (m *model) showResult(v outcome) tea.Cmd {
	m.result = &v
	m.offset = 0
	return m.pulseFocus()
}

func (m *model) resultStatus() string {
	color, label, icon := green, "Done", "✓"
	switch {
	case errors.Is(m.result.err, context.Canceled):
		color, label, icon = amber, "Cancelled", "–"
	case m.result.err != nil:
		color, label, icon = coral, "Action failed", "!"
		if m.review != nil && strings.HasPrefix(m.result.text, "Installed ") {
			label = "Installation incomplete"
		}
	}
	if m.pulse >= 2 {
		icon = []string{"◉", "◉", "◉", "◎", "◌", "·"}[m.pulse]
	}
	return m.paint(color, icon+"  "+label)
}

// Keep the content as plain text until after wrapping, so paths, warnings
// and error messages remain scrollable and cannot move the cursor.
func (m *model) detail(s string) string {
	trim := strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(trim, "Failed:"), strings.HasPrefix(trim, "Error ["):
		return m.paint(coral, s)
	case strings.HasPrefix(trim, "Warning:"), strings.HasPrefix(trim, "! Warning:"), strings.HasPrefix(trim, "Skipped duplicates:"), strings.Contains(trim, "may be replaced"):
		return m.paint(amber, s)
	case strings.HasPrefix(trim, "Installed "), strings.HasPrefix(trim, "✓ "):
		return m.accent(s)
	case strings.HasPrefix(s, "●  "):
		return m.paint(green, "●") + strings.TrimPrefix(s, "●")
	}
	if key, value, ok := strings.Cut(s, ": "); ok && len(key) < 32 {
		if strings.Contains(key, "path") || strings.Contains(key, "file") || key == "Global" || key == "Current project" {
			value = m.accent(value)
		}
		return m.dim(key+": ") + value
	}
	return s
}

func (m *model) heading() string {
	if m.showLogo() {
		return m.accent(brand) + m.dim("   /   ") + m.title
	}
	if m.review != nil {
		if m.result != nil {
			return "Installation summary"
		}
		if m.busy {
			return "Installing skills"
		}
		return m.paint(iris, "03 / 03   ") + m.title
	}
	if m.picker != nil {
		return m.paint(iris, "01 / 03   ") + m.title
	}
	if m.title == "Choose installation scope" {
		return m.paint(iris, "02 / 03   ") + m.title
	}
	return m.title
}
