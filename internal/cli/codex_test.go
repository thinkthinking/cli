package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thinkthinking/cli/internal/core/output"
)

func TestCodexCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	t.Setenv("CODEX_BIN", filepath.Join(home, "nonexistent-codex"))
	t.Setenv("HOME", t.TempDir())
	backup := filepath.Join(home, "custom auth.json")
	if err := os.WriteFile(backup, []byte(`{"token":"test-private-value"}`), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		root := NewRootCmd()
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(io.Discard)
		root.SetIn(strings.NewReader(""))
		root.SetArgs(append([]string{"codex"}, args...))
		err := root.Execute()
		return out.String(), err
	}
	if _, err := run("switch", "openai", "--auth-file", backup, "--dry-run"); err == nil {
		t.Fatal("accepted removed flag")
	}
	if _, err := os.Stat(filepath.Join(home, "auth.json")); !os.IsNotExist(err) {
		t.Fatal("removed flag must not cause a write")
	}
	if _, err := run("switch", "openai", "--auth-file", backup); err == nil || !strings.Contains(err.Error(), "Codex Desktop") {
		t.Fatalf("missing setup guidance: %v", err)
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	b, err := run("switch", "openai", "--auth-file", backup, "--pretty")
	if err != nil {
		t.Fatal(err)
	}
	var result output.Envelope
	if err := json.Unmarshal([]byte(b), &result); err != nil || !result.OK || strings.Contains(b, "test-private-value") {
		t.Fatal("bad success envelope")
	}
	for _, args := range [][]string{
		{}, {"switch"}, {"typo"}, {"switch", "unknown"}, {"refresh", "openai"},
		{"switch", "openai", "extra"}, {"switch", "zenmux", "--auth-file", backup}, {"switch", "openai", "--full-access-preset"},
		{"switch", "openai", "--auth-file="}, {"refresh", "--output="}, {"refresh", "--output", "--dry-run"},
		{"switch", "zenmux", "--output", "somewhere"},
	} {
		if _, err := run(args...); err == nil {
			t.Errorf("accepted invalid or incomplete command: %v", args)
		}
	}
	v, err := os.ReadFile(filepath.Join(home, "auth.json"))
	if err != nil || string(v) != `{"token":"test-private-value"}` {
		t.Fatal("did not restore auth")
	}
}
