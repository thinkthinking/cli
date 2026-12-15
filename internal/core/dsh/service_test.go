package dsh

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const fixture = `{"has_more":false,"data":[
 {"id":"z/test","display_name":"Z: Model","context_length":1050000,"max_tokens":128000,"input_modalities":["audio","image","file","text"],"capabilities":{"reasoning":false}},
 {"id":"a/test","context_length":1000000,"input_modalities":["text"]},
 {"id":"image/only","input_modalities":["image"]}]}`

func service(t *testing.T) *Service {
	t.Helper()
	return &Service{download: func(_ context.Context, url string) ([]byte, error) {
		if url != "https://zenmux.ai/api/anthropic/v1/models" {
			t.Fatal(url)
		}
		return []byte(fixture), nil
	}}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAuth(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ZENMUX_API_KEY", "test-private-value")
	s := service(t)
	res, err := s.Sync(t.Context(), Options{})
	if err != nil || !res.Changed || res.BackupFile != "" || res.ModelCount != 3 {
		t.Fatalf("create: %+v %v", res, err)
	}
	data := read(t, filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml"))
	if strings.Contains(data, "test-private-value") {
		t.Fatal("wrote API key")
	}
	root, err := decodePatch([]byte(data))
	if err != nil || len(root.Content) != 1 {
		t.Fatal("bad patch")
	}
	row := root.Content[0]
	if field(row, "id").Value != "llm-pi-ai" || field(row, "name").Value != pluginName {
		t.Fatal("wrong plugin")
	}
	route := field(field(field(row, "config"), "providers"), "zenmux")
	for k, want := range map[string]string{"displayName": "ZenMux", "apiKeyEnv": "ZENMUX_API_KEY", "baseURL": baseURL, "api": "anthropic-messages"} {
		if field(route, k).Value != want {
			t.Errorf("wrong %s", k)
		}
	}
	list := field(route, "models")
	var models []model
	if err := list.Decode(&models); err != nil || len(models) != 3 {
		t.Fatalf("invalid models: %v", err)
	}
	if m := models[0]; m.ID != "z/test" || m.Name != "Z: Model" || m.ContextWindow != 1050000 || m.MaxTokens != 128000 || !slices.Equal(m.Input, []string{"text", "image"}) {
		t.Errorf("wrong first model: %+v", m)
	}
	if models[1].Name != "a/test" || field(list.Content[1], "maxTokens") != nil || !slices.Equal(models[1].Input, []string{"text"}) || !slices.Equal(models[2].Input, []string{"image"}) {
		t.Error("unexpected defaults or modalities")
	}
	for i, m := range models {
		e := field(list.Content[i], "reasoningEfforts")
		if len(e.Content) != 8 || field(e, "off").ShortTag() != "!!null" || m.ReasoningEfforts != (efforts{Low: "low", Medium: "medium", High: "high"}) {
			t.Errorf("wrong reasoning for %s", m.ID)
		}
	}
	for _, only := range []bool{true, false} {
		r, err := s.Sync(t.Context(), Options{ModelsOnly: only})
		if err != nil || r.Changed || r.BackupFile != "" {
			t.Fatalf("not idempotent: %+v %v", r, err)
		}
	}
}

func TestRefreshPreservesPatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cordis.patch.yml")
	prefix := `# Existing patch
- id: custom
  config: {a: !!js 'ctx.name', b: 'keep'}
- id: llm-pi-ai
  name: "@deepseek-ai/dsh-llm-pi-ai"
  config:
    providers:
      other: {models: [{id: mine}]}
      zenmux:
        displayName:   Original  # keep spacing
        apiKeyEnv: OTHER_REF
        baseURL: https://example.invalid
`
	suffix := `        defaultMaxTokens: 987
# Unrelated plugin
- id: agent-default-model
  config: {model: custom}
`
	old := prefix + "        models:\n          - id: old\n" + suffix
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	s := service(t)
	res, err := s.Sync(t.Context(), Options{PatchFile: path, ModelsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	data := read(t, path)
	if read(t, res.BackupFile) != old || !strings.HasPrefix(data, prefix) || !strings.HasSuffix(data, suffix) || strings.Contains(data, "id: old") {
		t.Fatal("unexpected changes outside models or wrong backup")
	}
	if _, err := s.Sync(t.Context(), Options{PatchFile: path}); err != nil {
		t.Fatal(err)
	}
	data = read(t, path)
	if !strings.Contains(data, "apiKeyEnv: ZENMUX_API_KEY") || !strings.Contains(data, "a: !!js 'ctx.name'") || !strings.HasSuffix(data, suffix) || strings.Count(data, "id: llm-pi-ai") != 1 {
		t.Fatalf("auth did not safely merge existing provider:\n%s", data)
	}
}

func TestInsertRoute(t *testing.T) {
	for _, src := range []string{"# header\r\n", "# header\n[]\n", "# header\n- id: another\n  config: !!js 'foo'\n", "# header\n- {id: llm-pi-ai, config: {providers: {other: {}}}}"} {
		p, err := parsePatch([]byte(src), false)
		if err != nil {
			t.Fatal(err)
		}
		models, _ := parseModels([]byte(fixture))
		data, err := p.render(models)
		var doc yaml.Node
		if err != nil || yaml.Unmarshal(data, &doc) != nil || !strings.HasPrefix(string(data), "# header") || !strings.Contains(string(data), "\n      zenmux:") {
			t.Errorf("insert into %q: %v\n%s", src, err, data)
		}
	}
}

func TestRefuseUnsafeWrites(t *testing.T) {
	for _, src := range []string{"private-value: [", "not: a-list", "[]\n---\n[]", "- id: llm-pi-ai\n- id: llm-pi-ai", "- id: llm-pi-ai\n  name: other", "- id: llm-pi-ai\n  config: !!js 'private-value'", "- id: llm-pi-ai\n  config: {providers: {}, providers: {}}"} {
		if _, err := parsePatch([]byte(src), false); err == nil || strings.Contains(err.Error(), "private-value") {
			t.Errorf("should safely reject %q", src)
		}
	}
	path := filepath.Join(t.TempDir(), "cordis.patch.yml")
	s := service(t)
	if _, err := s.Sync(t.Context(), Options{PatchFile: path, ModelsOnly: true}); !errors.Is(err, missingRoute) {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"invalid", `{"data":[]}`, `{"data":[{}]}`, `{"data":[{"id":"id","input_modalities":["audio"]}]}`, strings.Replace(fixture, "a/test", "z/test", 1), strings.Replace(fixture, "false", "true", 1)} {
		s.download = func(context.Context, string) ([]byte, error) { return []byte(raw), nil }
		if _, err := s.Sync(t.Context(), Options{PatchFile: path}); err == nil || read(t, path) != "[]" {
			t.Fatal("invalid catalog accepted")
		}
	}
	s.download = func(context.Context, string) ([]byte, error) {
		return []byte(fixture), os.WriteFile(path, []byte("# concurrent edit"), 0600)
	}
	if _, err := s.Sync(t.Context(), Options{PatchFile: path}); err == nil || read(t, path) != "# concurrent edit" {
		t.Fatal("lost concurrent edit")
	}
}

func TestModelsListsCatalogWithoutWriting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	list, err := service(t).Models(t.Context())
	if err != nil || list.ModelCount != 3 || len(list.Models) != 3 {
		t.Fatalf("models: %+v %v", list, err)
	}
	if m := list.Models[0]; m.ID != "z/test" || m.Name != "Z: Model" || !slices.Equal(m.Input, []string{"text", "image"}) || list.Models[1].Name != "a/test" {
		t.Fatalf("unexpected entries: %+v", list.Models)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("browsing wrote files: %v %v", entries, err)
	}
}
