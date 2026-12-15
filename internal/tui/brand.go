package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

const brand = "thinkthinking"

// Four rows of 2×4-dot cells form a slanted lowercase wordmark. Each
// letter occupies the same columns throughout the animation, including
// the descender on the final g. No custom fonts or image protocol needed.
var glyphs = map[rune][4]string{
	't': {"  ⣶  ", "⠘⢻⡿⠛⠃", " ⢺⣧⣤ ", "     "},
	'h': {" ⣿    ", "⢸⣿⠟⢻⡇ ", "⣼⡇ ⣾⡇ ", "      "},
	'i': {" ⠿ ", "⢸⡿ ", "⣾⡇ ", "   "},
	'n': {"      ", "⢸⣿⠟⢻⡇ ", "⣾⡇ ⣾⡇ ", "      "},
	'k': {" ⣿   ", "⢸⣿⣴⠿⠃", "⣼⡏⠻⣷ ", "     "},
	'g': {"      ", "⢠⣾⠟⢿⡿ ", "⠸⣷⣴⣾⡇ ", "⢴⣦⣴⡿⠁ "},
}

const introFrames = 26

// A soft diagonal highlight travels over the whole name in about one second.
// Bubble Tea down-samples true color for terminals with a smaller palette.
func ink(col, row, frame int) string {
	r, g, b := 55+col*2, 205-col, 178+col
	if frame < introFrames {
		x := col + 2*row - (frame*4 - 12)
		light := max(0, 144-x*x)
		r += (240 - r) * light / 144
		g += (255 - g) * light / 144
		b += (255 - b) * light / 144
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}

type frameMsg struct{}

func (m *model) nextFrame() tea.Cmd {
	if m.tickPending {
		return nil
	}
	m.tickPending = true
	delay := 40 * time.Millisecond
	if m.busy {
		delay = 100 * time.Millisecond
	}
	return tea.Tick(delay, func(time.Time) tea.Msg { return frameMsg{} })
}

func (m *model) showLogo() bool {
	return m.home && len(m.stack) == 0 && !m.busy && m.result == nil && m.width >= 68 && m.height >= 17
}

func (m *model) header() []string {
	if m.showMark() {
		return m.mark()
	}
	if !m.showLogo() {
		return []string{"  " + m.accent(brand)}
	}
	rows := make([]string, 4)
	for row := range rows {
		var line strings.Builder
		line.WriteString("  ")
		col := 0
		for _, letter := range brand {
			for _, cell := range glyphs[letter][row] {
				if cell != ' ' && !m.noColor {
					line.WriteString(ink(col, row, m.frame))
				}
				line.WriteRune(cell)
				col++
			}
		}
		rows[row] = strings.TrimRight(line.String(), " ")
		if !m.noColor {
			rows[row] += "\x1b[0m"
		}
	}
	return rows
}

func (m *model) activity() string {
	frames := [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	return m.accent(frames[m.frame%len(frames)])
}
