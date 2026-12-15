package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/thinkthinking/cli/internal/core/configfile"
)

const rawFixture = `{"data":[
{"id":"openai/test","context_length":32000,"input_modalities":["text","file","image"],"output_modalities":["text"],"capabilities":{"reasoning":true}},
{"id":"other/test","context_length":8192,"input_modalities":["text"],"output_modalities":["text"]},
{"id":"other/no-tools","context_length":8192,"input_modalities":["text"],"output_modalities":["text"]},
{"id":"other/chat","input_modalities":["text"],"output_modalities":["text"]},
{"id":"other/image","input_modalities":["text"],"output_modalities":["image"]}]}`
const bundledFixture = `{"models":[{"slug":"test","display_name":"Native","supports_search_tool":true,"base_instructions":"do not copy"}]}`

func fixture(t *testing.T) (string, *Service) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	payload := `{"models":[{"slug":"openai/test","suitable_api":"responses, other","aliases":["test"],"description":"text ] and \""},{"slug":"other/test","suitable_api":"responses"},{"slug":"other/no-tools","suitable_api":"responses","supported_parameters":"temperature"},{"slug":"other/chat","suitable_api":"chat.completions"}]}`
	var page bytes.Buffer
	for _, chunk := range []string{payload[:13], payload[13:]} {
		b, _ := json.Marshal([]any{1, chunk})
		page.WriteString("<script>self.__next_f.push(" + string(b) + ")</script>")
	}
	return home, &Service{
		download: func(_ context.Context, url string) ([]byte, error) {
			switch url {
			case modelsURL:
				return []byte(rawFixture), nil
			case capabilitiesURL:
				return page.Bytes(), nil
			default:
				t.Fatalf("unexpected URL: %s", url)
				return nil, nil
			}
		},
		models: func(_ context.Context, args ...string) ([]byte, error) {
			if slices.Equal(args, []string{"--bundled"}) {
				return []byte(bundledFixture), nil
			}
			if len(args) != 2 || args[0] != "-c" || !strings.HasPrefix(args[1], "model_catalog_json=") {
				t.Fatalf("unexpected Codex args: %v", args)
			}
			var file string
			if err := json.Unmarshal([]byte(strings.TrimPrefix(args[1], "model_catalog_json=")), &file); err != nil {
				t.Fatal(err)
			}
			return os.ReadFile(file)
		},
	}
}
func writeFixture(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func readFixture(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected absent: %s; err=%v", path, err)
	}
}

func TestSwitchAndRefresh(t *testing.T) {
	home, s := fixture(t)
	ctx := t.Context()
	config := filepath.Join(home, "config.toml")
	auth := filepath.Join(home, "auth.json")
	dest := catalogIn(home)
	original := "# my settings\nsandbox_mode = 'read-only'\n[profiles.other]\nmodel_provider = 'other'\n"
	writeFixture(t, config, original)
	writeFixture(t, auth, `{"token":"synthetic-old"}`)
	stats, err := s.Refresh(ctx, "")
	if err != nil || stats.Counts != (Counts{Total: 5, Selectable: 2, Entries: 3, Excluded: 3, UnverifiedTools: 1}) {
		t.Fatalf("refresh: %+v %v", stats, err)
	}
	if readFixture(t, config) != original {
		t.Fatal("refresh switched account")
	}
	var cat catalog
	serialized := readFixture(t, dest)
	if err := json.Unmarshal([]byte(serialized), &cat); err != nil {
		t.Fatal(err)
	}
	if cat.Models[0].Slug != "test" || !cat.Models[0].Search || cat.Models[0].Display != "Native" || len(cat.Models[0].Levels) != 5 || !slices.Equal(cat.Models[0].Input, []string{"text", "image"}) || cat.Models[1].Visibility != "hide" || cat.Models[1].Slug != "openai/test" || len(cat.Models[2].Levels) != 0 || strings.Contains(serialized, "do not copy") {
		t.Fatalf("bad catalog: %s", serialized)
	}
	for i := 0; i < 2; i++ {
		res, err := s.Auth(ctx, "zenmux", AuthOptions{})
		if err != nil || res.Changed != (i == 0) || res.Catalog == nil || res.Catalog.Selectable != 2 {
			t.Fatalf("switch %d: %+v %v", i, res, err)
		}
		if i == 0 && readFixture(t, res.BackupFile) != original {
			t.Fatal("wrong backup")
		}
	}
	if !strings.Contains(readFixture(t, config), original) || readFixture(t, auth) != `{"token":"synthetic-old"}` {
		t.Fatal("switch lost unrelated settings or changed auth")
	}
	source := filepath.Join(home, "auth.json.bck")
	writeFixture(t, source, `{"token":"synthetic-new"}`)
	offline := &Service{}
	res, err := offline.Auth(ctx, "openai", AuthOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Catalog != nil || readFixture(t, auth) != readFixture(t, source) || readFixture(t, res.Auth.Backup) != `{"token":"synthetic-old"}` || readFixture(t, dest) != serialized {
		t.Fatal("OpenAI restore or backup incorrect")
	}
	b, _ := json.Marshal(res)
	if strings.Contains(string(b), "synthetic-") {
		t.Fatal("auth leaked")
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{auth, config, res.BackupFile, res.Auth.Backup} {
			st, err := os.Stat(path)
			if err != nil || st.Mode().Perm() != 0600 {
				t.Fatalf("private file permissions: %s", path)
			}
		}
	}
	if !strings.HasPrefix(readFixture(t, config), original) {
		t.Fatalf("unexpected OpenAI config: %s", readFixture(t, config))
	}
}

func TestDesktopWithoutCLI(t *testing.T) {
	home, s := fixture(t)
	t.Setenv("CODEX_BIN", "")
	t.Setenv("PATH", t.TempDir())
	s.models = debugModels
	config := filepath.Join(home, "config.toml")
	writeFixture(t, config, "")
	res, err := s.Auth(t.Context(), "zenmux", AuthOptions{})
	if err != nil || !res.Changed || res.Catalog.Entries != 2 || res.Catalog.Selectable != 2 {
		t.Fatalf("Desktop switch: %+v %v", res, err)
	}
	var cat catalog
	if err := json.Unmarshal([]byte(readFixture(t, catalogIn(home))), &cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Models) != 2 || cat.Models[0].Slug != "openai/test" || cat.Models[1].Slug != "other/test" {
		t.Fatalf("expected canonical Responses IDs: %+v", cat.Models)
	}
	before := readFixture(t, config)
	if _, err := s.Refresh(t.Context(), ""); err != nil || before != readFixture(t, config) {
		t.Fatalf("Desktop refresh: %v", err)
	}
}

func TestMissingConfigStopsBeforeSideEffects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// Nil callbacks would panic if any of these tried to run Codex or download.
	s := &Service{}
	_, switchErr := s.Auth(t.Context(), "zenmux", AuthOptions{})
	_, restoreErr := s.Auth(t.Context(), "openai", AuthOptions{})
	_, refreshErr := s.Refresh(t.Context(), filepath.Join(home, "custom.json"))
	for _, err := range []error{switchErr, restoreErr, refreshErr} {
		if err == nil || !strings.Contains(err.Error(), filepath.Join(home, ".codex", "config.toml")) || !strings.Contains(err.Error(), "install and start Codex Desktop or Codex CLI") {
			t.Errorf("expected Codex setup instructions: %v", err)
		}
	}
	absent(t, filepath.Join(home, ".codex"))
	absent(t, filepath.Join(home, "custom.json"))
	t.Setenv("CODEX_HOME", home)
	if err := os.Mkdir(filepath.Join(home, "config.toml"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "regular") {
		t.Fatalf("accepted directory as configuration: %v", err)
	}
}

func TestFailuresPreserveState(t *testing.T) {
	home, s := fixture(t)
	config := filepath.Join(home, "config.toml")
	auth := filepath.Join(home, "auth.json")
	source := filepath.Join(home, "auth.json.bck")
	dest := catalogIn(home)
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, dest, "old catalog")
	writeFixture(t, dest+".source.json", "old snapshot")
	writeFixture(t, config, "model_provider = 'zenmux'\n")
	writeFixture(t, auth, "old auth")
	for _, data := range []string{"", `{"synthetic-secret":`, "[]", "{}"} {
		if data != "" {
			writeFixture(t, source, data)
		}
		_, err := s.Auth(t.Context(), "openai", AuthOptions{})
		if err == nil || strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatalf("expected safe restore error: %v", err)
		}
	}
	load := s.models
	s.models = func(ctx context.Context, args ...string) ([]byte, error) {
		if args[0] == "-c" {
			return []byte(`{"models":[]}`), nil
		}
		return load(ctx, args...)
	}
	if _, err := s.Auth(t.Context(), "zenmux", AuthOptions{}); err == nil {
		t.Fatal("accepted mismatched catalog")
	}
	s.models = load
	if err := os.Mkdir(dest+".lock", 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(t.Context(), ""); err == nil {
		t.Fatal("ignored refresh lock")
	}
	if err := os.Remove(dest + ".lock"); err != nil {
		t.Fatal(err)
	}
	s.download = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	if _, err := s.Auth(t.Context(), "zenmux", AuthOptions{}); err == nil {
		t.Fatal("ignored network failure")
	}
	absent(t, dest+".lock")
	if readFixture(t, config) != "model_provider = 'zenmux'\n" || readFixture(t, auth) != "old auth" || readFixture(t, dest) != "old catalog" || readFixture(t, dest+".source.json") != "old snapshot" {
		t.Fatal("failure modified production files")
	}
}

func TestConfigEditing(t *testing.T) {
	preserve := "prompt = '''\r\n[model_providers.zenmux]\r\nmodel_provider = 'not a key'\r\n'''\r\n"
	profile := "[profiles.elsewhere]\r\nmodel_provider='another'\r\n"
	src := preserve + "'model_provider' = 'other'\r\n[model_providers.\"zenmux\"] # note\r\nname='old'\r\nextra=true\r\n" + profile
	path := filepath.Join(t.TempDir(), "models.json")
	b, err := accountConfig([]byte(src), "zenmux", path, true)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := toml.Unmarshal(b, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["sandbox_mode"] != "danger-full-access" || parsed["approval_policy"] != "never" || parsed["model_catalog_json"] != path || !bytes.Contains(b, []byte(preserve)) || !bytes.Contains(b, []byte(profile)) || !bytes.Contains(b, []byte("# note\r\n")) || !bytes.Contains(b, []byte("extra=true\r\n")) {
		t.Fatalf("bad config: %s", b)
	}
	again, err := accountConfig(b, "zenmux", path, true)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatal("preset not idempotent")
	}
	restored, err := accountConfig(b, "openai", path, false)
	if err != nil || strings.Contains(string(restored), "model_catalog_json") || !strings.Contains(string(restored), "danger-full-access") {
		t.Fatalf("unexpected restored config: %s %v", restored, err)
	}
	for _, src := range []string{"key = 'synthetic-secret\n", "model_providers={zenmux={name='synthetic-secret'}}"} {
		if _, err := accountConfig([]byte(src), "zenmux", path, false); err == nil || strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatalf("unsafe TOML accepted or leaked: %v", err)
		}
	}
}

func TestAccountLockAfterRefreshAndRollback(t *testing.T) {
	home, s := fixture(t)
	config := filepath.Join(home, "config.toml")
	writeFixture(t, config, "# original\n")
	if err := os.Mkdir(config+".lock", 0700); err != nil {
		t.Fatal(err)
	}
	_, err := s.Auth(t.Context(), "zenmux", AuthOptions{})
	if err == nil || !strings.Contains(err.Error(), "catalog refreshed") {
		t.Fatalf("missing partial completion report: %v", err)
	}
	if readFixture(t, config) != "# original\n" {
		t.Fatal("modified locked config")
	}
	_ = readFixture(t, catalogIn(home))
	// Simulate an external edit of the second target between staging and rename.
	auth := filepath.Join(home, "auth.json")
	writeFixture(t, auth, "original")
	writeFixture(t, config, "external edit")
	if err := configfile.Commit([]*configfile.Change{{Path: auth, Before: []byte("original"), After: []byte("restored")}, {Path: config, Before: []byte("stale"), After: []byte("new")}}, true); err == nil {
		t.Fatal("expected conflict")
	}
	if readFixture(t, config) != "external edit" || readFixture(t, auth) != "original" {
		t.Fatal("lost data on rollback")
	}
}

func TestModelsListsPickerWithoutWriting(t *testing.T) {
	home, s := fixture(t)
	list, err := s.Models(t.Context())
	if err != nil || list.ModelCount != 2 || list.Excluded != 3 || len(list.Models) != 2 {
		t.Fatalf("models: %+v %v", list, err)
	}
	if m := list.Models[0]; m.ID != "test" || m.Name != "Native" || m.Context != 32000 || !slices.Equal(m.Input, []string{"text", "image"}) || list.Models[1].ID != "other/test" {
		t.Fatalf("unexpected entries: %+v", list.Models)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("browsing wrote files: %v %v", entries, err)
	}
	s.download = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	if _, err := s.Models(t.Context()); err == nil {
		t.Fatal("expected download failure")
	}
}
