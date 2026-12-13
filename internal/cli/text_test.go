package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillsTextAndMachineModes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	path := filepath.Join(home, "skills.json")
	const data = `{"groups":[{"name":"Writing","skills":[{"name":"write","source":"https://github.com/demo/skills"}]},{"name":"Design","skills":[{"name":"ui","source":"https://example.org","bundle":true}]}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("THINKTHINKING_SKILLS_CATALOG", path)
	for _, flag := range []string{"--text", "--json"} {
		var out, diag bytes.Buffer
		if rc := execute([]string{flag, "skills", "list"}, strings.NewReader(""), &out, &diag); rc != 0 || diag.Len() != 0 || strings.Contains(out.String(), "\x1b") {
			t.Fatalf("unexpected output: %d, %s / %s", rc, &out, &diag)
		}
		if flag == "--json" {
			if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"source":"https://github.com/demo/skills"`) {
				t.Fatalf("missing source metadata: %s", &out)
			}
			continue
		}
		const want = "Skills  2 · Local file\n  Writing\n    write  demo/skills\n  Design\n    ui     https://example.org  [bundle]\n"
		if out.String() != want {
			t.Fatalf("expected grouped skills, got: %q", out.String())
		}
	}
}
