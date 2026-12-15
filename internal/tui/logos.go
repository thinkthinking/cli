package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Product marks drawn like the wordmark: five rows of 2×4-dot cells, traced
// from the single-color Lobe Icons and Simple Icons SVGs, tinted with each brand color.
type logo struct {
	rgb  string
	rows [5]string
}

var logos = map[string]logo{
	"codex": {"229;243;248", [5]string{
		"  ⣴⣿⣿⣷⣶⣦⣄",
		"⣴⣿⠿⣿⣿⣿⣿⣿⣿⡆",
		"⣿⣿⡷⢈⣿⣿⣿⣿⣿⣷",
		"⠸⣿⣶⣿⣷⣶⣶⣾⣿⠟",
		" ⠙⠻⠿⢿⣿⣿⠟",
	}},
	"claude": {"217;119;87", [5]string{
		"  ⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿",
		"  ⣿⣿ ⣿⣿⣿⣿⣿⣿ ⣿⣿",
		"⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿",
		"  ⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿",
		"   ⣿ ⣿    ⣿ ⣿",
	}},
	"wechat": {"7;193;96", [5]string{
		"⢀⣤⣶⣿⣿⣿⣶⣄",
		"⣾⣿⣧⣼⣿⣧⠼⣿⣇⣀⡀",
		"⢻⣿⣿⣿⣿⢱⣿⡟⣿⣿⢻⣷",
		" ⢹⠿⠿⠟⢸⣿⣿⣿⣿⣿⣿",
		"      ⠻⠿⠿⠿⢿⠁",
	}},
	"dsh": {"77;107;254", [5]string{
		" ⣠⣤⣶⣶⣶⣾⡀ ⣷⣄⣀⣀⡄",
		"⣼⠿⢿⣿⣿⣿⣿⣿⣦⡘⣿⡿⠛⠁",
		"⣿⡀  ⠙⢿⣿⣶⠙⣿⣿⠃",
		"⠸⣷⡀ ⢀⡀⠹⣿⣿⡿⠋",
		" ⠈⠻⠷⣾⣿⣷⠬⠛⠛⠂",
	}},
}

// The mark needs room for every menu row; smaller terminals, running
// operations and results keep the one-line header.
func (m *model) showMark() bool {
	return m.logo != "" && !m.busy && m.result == nil && m.width >= 40 && m.height >= 20
}

func (m *model) mark() []string {
	l := logos[m.logo]
	width := 0
	for _, row := range l.rows {
		width = max(width, ansi.StringWidth(row))
	}
	rows := make([]string, len(l.rows))
	for i, row := range l.rows {
		rows[i] = "  " + m.paint(l.rgb, row)
		if i == len(l.rows)/2 {
			rows[i] += strings.Repeat(" ", width-ansi.StringWidth(row)+3) + m.accent(brand)
		}
	}
	return rows
}
