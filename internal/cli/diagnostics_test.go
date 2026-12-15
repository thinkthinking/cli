package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagnosticCommandsDontRevealCredentials(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, "codex")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", codex)
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	t.Setenv("ZENMUX_API_KEY", "secret-key-in-environment")
	t.Setenv("WECHAT_APP_SECRET", "secret-wechat-in-environment")
	t.Chdir(t.TempDir())
	if err := os.Mkdir(codex, 0700); err != nil {
		t.Fatal(err)
	}
	patch := filepath.Join(home, "test.yml")
	files := map[string]string{
		filepath.Join(home, "settings.json"): `{"env":{"ANTHROPIC_AUTH_TOKEN":"secret-claude"},"modelPicker":{"options":[{"model":"secret-model"}]}}`,
		filepath.Join(codex, "config.toml"): `model_provider = "zenmux"
model = "example-model"
model_catalog_json = "catalog.json"
[model_providers.zenmux]
api_key = "secret-provider-in-toml"
`,
		filepath.Join(codex, "catalog.json"): `{"models":[{"id":"demo"},{"id":"another"}]}`,
		filepath.Join(codex, "auth.json"):    `{"token":"secret-token-in-auth"}`,
		patch: `- id: llm-pi-ai
  config:
    providers:
      zenmux:
        apiKey: !!js 'throw "secret-expression-in-yaml"'
        models:
          - id: demo
`,
	}
	for p, text := range files {
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"claude", "status"}, `"model_count":1`},
		{[]string{"claude-code", "status", "--settings-file", filepath.Join(home, "missing.json")}, `"config_state":"missing"`},
		{[]string{"doctor"}, `"checks":[`},
		{[]string{"codex", "status"}, `"model_count":2`},
		{[]string{"dsh", "status", "--patch-file", patch}, `"model_count":1`},
		{[]string{"dsh", "status", "--patch-file", filepath.Join(home, "missing.yml")}, `"config_state":"missing"`},
	} {
		var out, diag bytes.Buffer
		if rc := execute(tc.args, strings.NewReader(""), &out, &diag); rc != 0 || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String()+diag.String(), "secret-") || diag.Len() != 0 {
			t.Fatalf("%v = %s (%s)", tc.args, out.String(), diag.String())
		}
	}
	for path, text := range files {
		if data, err := os.ReadFile(path); err != nil || string(data) != text {
			t.Fatalf("diagnostic command modified %s", path)
		}
	}
}

func TestArgumentCompletion(t *testing.T) {
	t.Setenv("THINKTHINKING_SKILLS_CATALOG", "https://example.invalid/not-contacted")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"skills", "install", "--scope", "g"}, "global\n:4"},
		{[]string{"skills", "install", "verc"}, "vercel-react-best-practices\n:4"},
		{[]string{"skills", "install", "void", "vo"}, ":4"},
		{[]string{"config", "set", "output.quiet", "f"}, "false\n:4"},
		{[]string{"convert", "--theme", "newsp"}, "newspaper\n:4"},
		{[]string{"claude", "switch", "ze"}, "zenmux\n:4"},
		{[]string{"dsh", "switch", "ze"}, "zenmux\n:4"},
	} {
		var out, diag bytes.Buffer
		if rc := execute(append([]string{"__complete"}, tc.args...), strings.NewReader(""), &out, &diag); rc != 0 || strings.TrimSpace(out.String()) != tc.want {
			t.Fatalf("%v = %q (%s)", tc.args, out.String(), diag.String())
		}
	}
}
