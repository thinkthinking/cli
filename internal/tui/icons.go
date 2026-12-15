package tui

// One-cell glyphs for menu rows, keyed by label so every page stays a plain
// list. They are text-presentation symbols, never emoji, so rows keep their
// width in any terminal font.
var icons = map[string]string{
	"WeChat publishing":       "✎",
	"Codex config":            "❯",
	"Claude Code config":      "✻",
	"DeepSeek Harness config": "≋",
	"Install skills":          "✦",
	"Build information":       "ⓘ",

	"Convert Markdown":         "✎",
	"Create a draft":           "▤",
	"Set default theme":        "◐",
	"View settings":            "≡",
	"Configuration paths":      "⌂",
	"Initialize configuration": "✚",
	"Show article summary":     "≡",
	"Open browser preview":     "◎",
	"Copy rich HTML":           "⧉",
	"Save HTML to file":        "↓",
	"Write file":               "↓",
	"Create WeChat draft":      "↑",
	"Back to editing":          "←",

	"Switch provider":       "⇄",
	"Configure ZenMux":      "⇄",
	"Refresh ZenMux models": "↻",
	"Browse all models":     "≡",
	"View status":           "◉",
	"OpenAI":                "❯",
	"ZenMux":                "◈",

	"Global":          "◎",
	"Current project": "▣",
}

// Brand glyphs carry their product color; the rest stay quiet.
var tints = map[string]string{
	"●": green,
	"✎": "7;193;96",
	"❯": white,
	"✻": "217;119;87",
	"≋": "77;107;254",
	"✦": iris,
	"◈": mint,
}

func (m *model) icon(label string) string {
	if glyph, ok := icons[label]; ok {
		return glyph
	}
	if m.title == "Default theme" {
		return "◐"
	}
	return ""
}
