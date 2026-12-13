package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thinkthinking/cli/internal/core/output"
)

func TestOutputModes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	patch := filepath.Join(t.TempDir(), "missing patch.yml")
	t.Setenv("WECHAT_APP_SECRET", "do-not-leak-this-secret")
	for _, tc := range []struct {
		args []string
		code int
		json bool
		want string
	}{
		{[]string{"--version"}, 0, true, "version"}, {[]string{"--text", "--version"}, 0, false, "thinkthinking "},
		{[]string{"--text", "config", "list"}, 0, false, "Configuration"}, {[]string{"--json", "config", "list"}, 0, true, "wechat"},
		{[]string{"convert", "-"}, 0, true, "html"}, {[]string{"--text", "convert", "-"}, 0, false, "Converted Markdown"}, {[]string{"wechat", "convert", "--stdin", "--pretty"}, 0, true, "html"},
		{[]string{"draft", "file.md"}, 1, true, "required flag"}, {[]string{"wechat", "post", "file.md"}, 1, true, "required flag"},
		{[]string{"--text", "unknown"}, 1, false, "unknown command"}, {[]string{"codex", "switch", "openai"}, 1, true, "FILE_NOT_FOUND"}, {[]string{"tui", "--json"}, 1, true, "interactive terminal"}, {[]string{"codex", "--json"}, 1, true, "interactive terminal"},
		{[]string{"dsh", "switch", "zenmux", "--dry-run", "--patch-file", patch}, 1, true, "unknown flag"},
		{[]string{"dsh", "--json"}, 1, true, "interactive terminal"},
		{[]string{"dsh", "switch"}, 1, true, "interactive terminal"},
		{[]string{"dsh", "refresh-models"}, 1, true, "interactive terminal"},
		{[]string{"dsh", "refresh", "--patch-file", patch}, 1, true, "dsh switch zenmux"},
		{[]string{"--text", "deepseek-harness", "refresh-models", "zenmux", "--patch-file", patch}, 1, false, "dsh switch zenmux"},
		{[]string{"dsh", "switch", "openai"}, 1, true, "INVALID_INPUT"},
		{[]string{"dsh", "refresh", "zenmux", "extra"}, 1, true, "INVALID_INPUT"},
		{[]string{"dsh", "auth", "zenmux", "--patch-file="}, 1, true, "needs a path"},
		{[]string{"dsh", "switch", "zenmux", "--patch-file", "--dry-run"}, 1, true, "needs a path"},
		{[]string{"--text", "--json", "config", "list"}, 1, true, "none of the others"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var out, diag bytes.Buffer
			rc := execute(tc.args, strings.NewReader("# Hello\n\nArticle body."), &out, &diag)
			if rc != tc.code {
				t.Fatalf("exit %d; %s / %s", rc, out.String(), diag.String())
			}
			got := out.String()
			if tc.json {
				var e output.Envelope
				if err := json.Unmarshal(out.Bytes(), &e); err != nil || e.OK != (rc == 0) || diag.Len() != 0 {
					t.Fatalf("invalid envelope or diagnostics: %s / %s", got, diag.String())
				}
			} else if rc != 0 {
				if got != "" {
					t.Fatalf("text error on stdout: %s", got)
				}
				got = diag.String()
			} else if strings.Contains(got, "<section") || strings.Contains(got, `"ok":`) {
				t.Fatal("unexpected HTML/JSON in human summary")
			}
			if !strings.Contains(got, tc.want) || strings.Contains(got, "do-not-leak-this-secret") {
				t.Fatalf("unexpected output: %s", got)
			}
		})
	}
}
func TestConvertPreservesSource(t *testing.T) {
	file := filepath.Join(t.TempDir(), "input.md")
	if err := os.WriteFile(file, []byte("# Original"), 0600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if execute([]string{"convert", file, "-o", file}, strings.NewReader(""), &b, &b) == 0 {
		t.Fatal("converted onto source")
	}
	s, _ := os.ReadFile(file)
	if string(s) != "# Original" {
		t.Fatal("source modified")
	}
}

func TestExplicitConfigIsUsedForWritingAndReading(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(t.TempDir(), "custom.yaml")
	for _, args := range [][]string{{"init"}, {"config", "set", "wechat.default_theme", "midnight"}, {"config", "get", "wechat.default_theme"}, {"config", "path"}} {
		var out, diag bytes.Buffer
		if rc := execute(append([]string{"--config", path}, args...), strings.NewReader(""), &out, &diag); rc != 0 {
			t.Fatalf("%v: %s %s", args, out.String(), diag.String())
		}
		if args[0] == "config" && args[1] == "get" && !strings.Contains(out.String(), `"value":"midnight"`) {
			t.Fatal(out.String())
		}
		if args[len(args)-1] == "path" && !strings.Contains(out.String(), path) {
			t.Fatal(out.String())
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".thinkthinking", "config.yaml")); !os.IsNotExist(err) {
		t.Fatal("custom config modified user configuration")
	}
}
