package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTerminalText(t *testing.T) {
	for _, tc := range []struct {
		cmd, title string
		data       map[string]any
	}{
		{"convert", "Converted Markdown", map[string]any{"title": "Test", "html": "<section>", "warnings": []string{"open preview manually"}}},
		{"draft", "Draft created in WeChat", map[string]any{"title": "Post", "media_id": "123"}},
		{"list", "Configuration", map[string]any{"wechat": map[string]any{"app_id": "wx123"}}},
		{"switch", "Codex operation complete", map[string]any{"provider": "openai"}},
		{"claude", "Claude Code operation complete", map[string]any{"model_count": 164}},
		{"claude-models", "openai/test", map[string]any{"models": []map[string]string{{"id": "openai/test", "display_name": "OpenAI: Test"}}}},
		{"dsh", "DeepSeek Harness operation complete", map[string]any{"model_count": 17}},
		{"skills", "Skills installed · 2", map[string]any{"path": "example", "installed": []string{"one", "two"}}},
		{"upgrade", "Upgraded thinkthinking 1.0.0 → 1.1.0", map[string]any{"status": "upgraded", "current_version": "1.0.0", "latest_version": "1.1.0", "path": "example"}},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			var out, diag, plain bytes.Buffer
			if err := NewTerminalWriter(&out, &diag, tc.cmd, true).Success(tc.data); err != nil {
				t.Fatal(err)
			}
			if err := NewTextWriter(&plain, &diag, tc.cmd).Success(tc.data); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if !strings.Contains(got, tc.title) || !strings.Contains(got, "\x1b[38;2;") || ansi.Strip(got) != plain.String() || diag.Len() != 0 {
				t.Fatalf("unexpected terminal or plain output: %q / %q", got, plain.String())
			}
			if tc.cmd == "convert" && (strings.Contains(got, "<section>") || !strings.Contains(got, coral+"m! Warning:") || !strings.Contains(got, "open preview manually")) {
				t.Fatal(got)
			}
		})
	}
}

func TestDiagnosticColorAndProgress(t *testing.T) {
	for _, color := range []bool{true, false} {
		var out, diag bytes.Buffer
		w := NewTerminalWriter(&out, &diag, "skills", color)
		Progress(&diag, color, "[1/2]", "Installing demo\r\x1b[2J")
		err := w.Error(New("SKILL_INSTALL_ERROR", "incomplete").WithDetails(map[string]any{"failed": []string{"demo: not found\x1b[2J"}}))
		got := diag.String()
		if err != nil || out.Len() != 0 || strings.ContainsAny(got, "\r") || strings.Contains(got, "\x1b[2J") || !strings.Contains(got, "[1/2]") || !strings.Contains(got, "demo: not found") || strings.Contains(got, "\x1b") != color || strings.Contains(got, coral+"mError") != color {
			t.Fatalf("unexpected diagnostics: %q (%v)", got, err)
		}
	}
}
