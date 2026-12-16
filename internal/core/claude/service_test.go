package claude

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fixture = `{"data":[{"id":"openai/test","display_name":"OpenAI: Test"},{"id":"deepseek/v4","input_modalities":["audio"]},{"id":"anthropic/claude-test"}],"has_more":false}`
const base = "https://zenmux.ai/api/anthropic"

func setup(t *testing.T) *Service {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv(baseKey, "")
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "")
	t.Setenv("ZENMUX_API_KEY", "secret-value")
	return &Service{download: func(_ context.Context, url string) ([]byte, error) {
		if url != base+"/v1/models" {
			t.Fatal(url)
		}
		return []byte(fixture), nil
	}}
}
func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func write(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(DefaultSettings(), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchAndRefresh(t *testing.T) {
	s := setup(t)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "secret-old")
	res, err := s.Sync(t.Context(), "", false)
	if err != nil || !res.Changed || res.ModelCount != 3 || res.BackupFile != "" {
		t.Fatalf("switch: %+v %v", res, err)
	}
	data := read(t, DefaultSettings())
	cfg, err := parseSettings([]byte(data))
	if err != nil || strings.Contains(data, "secret-") || cfg.root["apiKeyHelper"] != keyHelper() || cfg.env[baseKey] != base || cfg.env["ANTHROPIC_AUTH_TOKEN"] != "" || cfg.picker["replaceBuiltInOptions"] != true || len(cfg.options) != 3 {
		t.Fatalf("settings %v: %s", err, data)
	}
	for k, want := range gatewayEnvDefaults {
		if cfg.env[k] != want {
			t.Fatalf("env[%s] = %v, want %q: %s", k, cfg.env[k], want, data)
		}
	}
	for i, id := range []string{"openai/test", "deepseek/v4", "anthropic/claude-test"} {
		if cfg.options[i].(object)["model"] != id {
			t.Fatal(cfg.options)
		}
	}
	if cfg.options[0].(object)["label"] != "OpenAI: Test" || cfg.options[1].(object)["label"] != "deepseek/v4" {
		t.Fatal(cfg.options)
	}
	for _, only := range []bool{true, false} {
		r, err := s.Sync(t.Context(), "", only)
		if err != nil || r.Changed || r.BackupFile != "" {
			t.Fatalf("not idempotent: %+v %v", r, err)
		}
	}
	status, err := s.Status("")
	if err != nil || status.ConfigState != "readable" || !status.ZenMuxConfigured || !status.ZenMuxKeyPresent || status.ModelCount != 3 {
		t.Fatalf("status: %+v %v", status, err)
	}
}

func TestSwitchPreservesExplicitGatewayEnv(t *testing.T) {
	s := setup(t)
	write(t, `{"env":{"CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS":"0","CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC":""}}`)
	res, err := s.Sync(t.Context(), "", false)
	if err != nil || !res.Changed {
		t.Fatalf("switch: %+v %v", res, err)
	}
	cfg, err := parseSettings([]byte(read(t, DefaultSettings())))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.env["CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS"] != "0" || cfg.env["CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"] != "" || cfg.env["CLAUDE_CODE_ATTRIBUTION_HEADER"] != "0" {
		t.Fatalf("unexpected gateway env: %+v", cfg.env)
	}
}

func TestRefreshShellRoutePreservesSettings(t *testing.T) {
	s := setup(t)
	t.Setenv(baseKey, base+"/")
	old := `{"model":"my-default","env":{"KEEP":"yes"},"apiKeyHelper":"private-command","number":9007199254740993,"permissions":{"deny":["Read(.env)"]},"availableModels":["openai/test"],"modelPicker":{"replaceBuiltInOptions":false,"options":[{"model":"custom"},{"model":"deepseek/v4","label":"mine"},{"model":"gone","description":"ZenMux · gone"}]}}`
	write(t, old)
	r, err := s.Sync(t.Context(), "", true)
	if err != nil || !r.ModelsOnly || read(t, r.BackupFile) != old || len(r.Warnings) != 1 {
		t.Fatalf("refresh: %+v %v", r, err)
	}
	for _, file := range []string{DefaultSettings(), r.BackupFile} {
		if st, e := os.Stat(file); e != nil || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
			t.Fatalf("not private: %s", file)
		}
	}
	data := read(t, DefaultSettings())
	cfg, err := parseSettings([]byte(data))
	if err != nil || len(cfg.options) != 4 || cfg.picker["replaceBuiltInOptions"] != false || strings.Contains(data, "gone") || cfg.options[1].(object)["label"] != "mine" {
		t.Fatal(data)
	}
	before, _ := parseSettings([]byte(old))
	delete(before.root, "modelPicker")
	delete(cfg.root, "modelPicker")
	a, _ := json.Marshal(before.root)
	b, _ := json.Marshal(cfg.root)
	if string(a) != string(b) {
		t.Fatalf("other settings changed: %s", b)
	}
}
func TestRejectUnsafeSettings(t *testing.T) {
	s := setup(t)
	s.download = func(context.Context, string) ([]byte, error) { t.Fatal("unexpected download"); return nil, nil }
	if _, err := s.Sync(t.Context(), "", true); err == nil {
		t.Fatal("missing route")
	}
	for _, src := range []string{"", `null`, `[]`, `{} {}`, `{"env":false}`, `{"env":{"KEY":12}}`, `{"modelPicker":{"options":[{}]}}`, `{"apiKeyHelper":"secret-value"}`, `{"env":{"ANTHROPIC_AUTH_TOKEN":"secret-value"}}`} {
		write(t, src)
		if _, err := s.Sync(t.Context(), "", false); err == nil || strings.Contains(err.Error(), "secret-value") || read(t, DefaultSettings()) != src {
			t.Fatal(src, err)
		}
	}
	t.Setenv(baseKey, base)
	write(t, `{"env":{"ANTHROPIC_BASE_URL":"https://other.invalid"}}`)
	if _, err := s.Sync(t.Context(), "", true); err == nil {
		t.Fatal("ignored settings override")
	}
}
func TestRejectPartialAndConcurrentChanges(t *testing.T) {
	s := setup(t)
	write(t, `{}`)
	for _, raw := range []string{"invalid", `{"data":[]}`, `{"data":[{"id":" "}]}`, `{"data":[{"id":"a"},{"id":"a"}]}`, `{"data":[{"id":"a"}],"has_more":true}`} {
		s.download = func(context.Context, string) ([]byte, error) { return []byte(raw), nil }
		if _, err := s.Sync(t.Context(), "", false); err == nil || read(t, DefaultSettings()) != "{}" {
			t.Fatal(raw)
		}
	}
	s.download = func(context.Context, string) ([]byte, error) {
		write(t, `{"theme":"dark"}`)
		return []byte(fixture), nil
	}
	if _, err := s.Sync(t.Context(), "", false); err == nil || read(t, DefaultSettings()) != `{"theme":"dark"}` {
		t.Fatal("overwrote concurrent edit")
	}
}
func TestKeyHelper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell")
	}
	for _, endpoint := range []string{base, "https://other.invalid"} {
		cmd := exec.Command("/bin/sh", "-c", keyHelper())
		cmd.Env = []string{baseKey + "=" + endpoint, "ZENMUX_API_KEY=fixture-only"}
		out, err := cmd.Output()
		if endpoint == base && (err != nil || string(out) != "fixture-only") || endpoint != base && (err == nil || len(out) != 0) {
			t.Fatal("unexpected helper result")
		}
	}
}
func TestDefaultPath(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, err := settingsPath("")
	if err != nil || path != filepath.Join(home, ".claude", "settings.json") {
		t.Fatal(path, err)
	}
}
