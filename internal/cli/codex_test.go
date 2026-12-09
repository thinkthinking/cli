package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thinkthinking/cli/internal/core/output"
)

func TestCodexMenu(t *testing.T) {
	for _, tc := range []struct {
		input, initial, action, provider string
		cancel                           bool
	}{
		{"invalid\n1\n2\n", "", "auth", "openai", false},
		{"refresh-models\nZenMux\n", "", "refresh-models", "zenmux", false},
		{"1\n", "auth", "auth", "zenmux", false},
		{"q\n", "", "", "", true}, {"auth\n", "", "", "", true},
	} {
		var prompts bytes.Buffer
		a, p, err := codexMenu(strings.NewReader(tc.input), &prompts, tc.initial, true)
		if tc.cancel {
			if !errors.Is(err, io.EOF) {
				t.Fatalf("did not cancel on %q", tc.input)
			}
			continue
		}
		if err != nil || a != tc.action || p != tc.provider || prompts.Len() == 0 {
			t.Fatalf("%q: %q %q %v", tc.input, a, p, err)
		}
	}
}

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
	b, err := run("auth", "openai", "--auth-file", backup, "--dry-run", "--pretty")
	if err != nil {
		t.Fatal(err)
	}
	var result output.Envelope
	if err := json.Unmarshal([]byte(b), &result); err != nil || !result.OK || strings.Contains(b, "test-private-value") {
		t.Fatal("bad success envelope")
	}
	if _, err := os.Stat(filepath.Join(home, "auth.json")); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote auth")
	}
	for _, args := range [][]string{
		{}, {"auth"}, {"refresh-models"}, {"typo"}, {"auth", "unknown"}, {"refresh-models", "openai"},
		{"auth", "openai", "extra"}, {"auth", "zenmux", "--auth-file", backup}, {"auth", "openai", "--full-access-preset"},
		{"auth", "openai", "--auth-file="}, {"refresh-models", "zenmux", "--output="}, {"refresh-models", "zenmux", "--output", "--dry-run"},
		{"auth", "zenmux", "--output", "somewhere"},
	} {
		if _, err := run(args...); err == nil {
			t.Errorf("accepted invalid or incomplete command: %v", args)
		}
	}
	if _, err := run("auth", "openai", "--auth-file", backup); err != nil {
		t.Fatal(err)
	}
	v, err := os.ReadFile(filepath.Join(home, "auth.json"))
	if err != nil || string(v) != `{"token":"test-private-value"}` {
		t.Fatal("did not restore auth")
	}
}
