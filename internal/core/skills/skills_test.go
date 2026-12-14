package skills

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLiveCatalogAndFallback(t *testing.T) {
	t.Setenv("THINKTHINKING_SKILLS_CATALOG", "")
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	var payload string
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != catalogURL {
			t.Fatalf("unexpected request %s", req.URL)
		}
		if payload == "" {
			return nil, errors.New("offline")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})
	c, err := Load(t.Context())
	if err != nil || !strings.Contains(c.Origin, "Bundled") || len(c.Groups) == 0 {
		t.Fatalf("snapshot: %+v %v", c, err)
	}
	for _, skill := range []string{"one", "two"} {
		payload = `{"groups":[{"name":"Live","skills":[{"source":"org/repo","name":"` + skill + `"}]}]}`
		c, err = Load(t.Context())
		if err != nil || c.Origin != "GitHub" || len(c.Groups) != 1 || c.Groups[0].Skills[0].Name != skill {
			t.Fatalf("stale result: %+v %v", c, err)
		}
	}
	payload = `{}`
	if _, err := Load(t.Context()); err == nil {
		t.Fatal("invalid catalog was silently replaced")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	payload = ""
	if _, err := Load(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored: %v", err)
	}
}

func TestBundledPlatformSkills(t *testing.T) {
	c, err := parse(bundled, "test")
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[string]map[string]string{
		"Cloudflare": {
			"void":       "https://github.com/voidzero-dev/void",
			"cloudflare": "https://github.com/cloudflare/skills",
		},
		"Vercel": {
			"vercel-react-best-practices": "https://github.com/vercel-labs/agent-skills",
			"web-design-guidelines":       "https://github.com/vercel-labs/agent-skills",
		},
	}
	for _, group := range c.Groups {
		entries := wanted[group.Name]
		for _, entry := range group.Skills {
			if source, ok := entries[entry.Name]; ok {
				if source != entry.Source || entry.Bundle {
					t.Fatalf("unexpected entry: %+v", entry)
				}
				plan, err := c.Prepare(t.Context(), []string{entry.Name})
				if err != nil || len(plan.Targets) != 1 || !slices.Equal(plan.Targets[0].Members, []string{entry.Name}) {
					t.Fatalf("unexpected plan: %+v, %v", plan, err)
				}
				delete(entries, entry.Name)
			}
		}
	}
	for group, entries := range wanted {
		if len(entries) != 0 {
			t.Errorf("missing %s entries: %v", group, entries)
		}
	}
}

func TestRejectInvalidEntries(t *testing.T) {
	for _, raw := range []string{
		`{"name":"a","source":"--global"}`, `{"name":"--help","source":"owner/repo"}`,
		`{"name":"a","source":"file:///tmp/a"}`, `{"name":"a","source":"owner/repo","cmd":"other"}`,
		`{"name":"a","source":"https://host.com/;second"}`, `{"name":"a","source":"owner/repo"},{"name":"A","source":"owner/repo"}`,
	} {
		if _, err := parse([]byte(`{"groups":[{"name":"g","skills":[`+raw+`]}]}`), "test"); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestBundleDedupAndScope(t *testing.T) {
	c, err := parse([]byte(`{"groups":[{"name":"UI","skills":[{"name":"frontend-design","source":"org/design"},{"name":"example-bundle","source":"https://example.org/","bundle":true}]}]}`), "test")
	if err != nil {
		t.Fatal(err)
	}
	index := func(context.Context, string) ([]string, error) {
		return []string{"react", "frontend-design", "other"}, nil
	}
	for _, names := range [][]string{{"example-bundle"}, {"example-bundle", "frontend-design"}} {
		p, err := c.prepare(t.Context(), names, index)
		if err != nil || p.Count != len(names)+1 || !slices.Equal(p.Skipped, []string{"frontend-design"}) {
			t.Fatal(p, err)
		}
		target := p.Targets[0]
		if !slices.Equal(target.Members, []string{"react", "other"}) || slices.Contains(target.args(Project), "--global") || !slices.Contains(target.args(Global), "--global") {
			t.Fatal(target)
		}
	}
	for _, bad := range [][]string{nil, {"unknown"}, {"frontend-design", "frontend-design"}} {
		if _, err := c.Prepare(t.Context(), bad); err == nil {
			t.Fatal(bad)
		}
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	wd, _ := os.Getwd()
	for scope, base := range map[string]string{Project: wd, Global: home} {
		got, err := Destination(scope)
		if err != nil || got.Path != filepath.Join(base, ".agents", "skills") || got.ClaudePath != filepath.Join(base, ".claude", "skills") {
			t.Fatal(got, err)
		}
	}
}

func TestClaudeConfigDirOnlyOverridesGlobal(t *testing.T) {
	custom := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	t.Chdir(t.TempDir())
	wd, _ := os.Getwd()
	for scope, base := range map[string]string{Project: filepath.Join(wd, ".claude"), Global: custom} {
		dirs, err := Destination(scope)
		if err != nil || dirs.ClaudePath != filepath.Join(base, "skills") {
			t.Fatal(dirs, err)
		}
	}
}

func TestNativeSymlinkArgs(t *testing.T) {
	target := Target{Entry: Entry{Source: "org/repo"}, Members: []string{"alpha", "beta"}}
	for _, scope := range []string{Project, Global} {
		want := []string{"--yes", "skills@1.10.1", "add", "org/repo", "--agent", "universal", "claude-code", "--yes"}
		if scope == Global {
			want = append(want, "--global")
		}
		want = append(want, "--skill", "alpha", "beta")
		if got := target.args(scope); !slices.Equal(got, want) {
			t.Fatalf("%s: got %q, want %q", scope, got, want)
		}
	}
}
