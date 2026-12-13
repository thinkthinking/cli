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
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	wd, _ := os.Getwd()
	for scope, base := range map[string]string{Project: wd, Global: home} {
		got, err := Destination(scope)
		if err != nil || got != filepath.Join(base, ".agents", "skills") {
			t.Fatal(got, err)
		}
	}
}
