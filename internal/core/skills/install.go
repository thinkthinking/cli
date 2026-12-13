package skills

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/thinkthinking/cli/internal/core/output"
)

type Report struct {
	Scope     string   `json:"scope"`
	Path      string   `json:"path"`
	Installed []string `json:"installed"`
	Failed    []string `json:"failed,omitempty"`
	Skipped   []string `json:"duplicates_skipped,omitempty"`
}

func (p Plan) Start(scope string) (*Report, error) {
	dir, err := Destination(scope)
	if err != nil {
		return nil, err
	}
	if _, err := exec.LookPath("npx"); err != nil {
		return nil, errors.New("npx not found; install Node.js 22.20+ with npm first")
	}
	return &Report{Scope: scope, Path: dir, Skipped: p.Skipped, Installed: []string{}}, nil
}

func (t Target) args(scope string) []string {
	// The first --yes belongs to npm, the second to skills. Universal is
	// explicit so installation never fans out to every detected agent.
	a := []string{"--yes", "skills@1.10.1", "add", t.Source, "--agent", "universal", "--copy", "--yes"}
	if scope == Global {
		a = append(a, "--global")
	}
	return append(append(a, "--skill"), t.Members...)
}

// Keep a short tail for actionable failures without mixing npx output into
// the terminal renderer or the JSON envelope.
type tail []byte

func (b *tail) Write(p []byte) (int, error) {
	const limit = 2048
	*b = append(*b, p[max(0, len(p)-limit):]...)
	if len(*b) > limit {
		*b = (*b)[len(*b)-limit:]
	}
	return len(p), nil
}

// Run is intentionally sequential: skills updates the same lock file for
// every source. Both interfaces consume one target at a time for progress.
func (r *Report) Run(ctx context.Context, t Target) {
	if len(t.Members) == 0 {
		r.Failed = append(r.Failed, t.Name+": no skills selected")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	// npm exec checks devEngines at its local prefix, even for standalone
	// tools. Isolate npm from the project but keep the cwd for skills.
	prefix, err := os.MkdirTemp("", "thinkthinking-npx-*")
	if err != nil {
		r.Failed = append(r.Failed, fmt.Sprintf("%s: create temporary npm prefix: %v", t.Name, err))
		return
	}
	defer os.RemoveAll(prefix)
	cmd := npxCommand(ctx, append([]string{"--prefix", prefix}, t.args(r.Scope)...))
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "GIT_TERMINAL_PROMPT=0", "DISABLE_TELEMETRY=1", "npm_config_update_notifier=false")
	var log tail
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Run(); err != nil {
		detail := strings.Join(strings.Fields(output.Printable(ansi.Strip(string(log)))), " ")
		if ctx.Err() != nil {
			err = ctx.Err()
			detail = ""
		}
		r.Failed = append(r.Failed, fmt.Sprintf("%s: %v %s", t.Name, err, ansi.TruncateLeft(detail, max(0, ansi.StringWidth(detail)-320), "…")))
		return
	}
	// URL bundles can match only a subset and still exit zero.
	for _, name := range t.Members {
		path := filepath.Join(r.Path, strings.ToLower(name), "SKILL.md")
		if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
			r.Failed = append(r.Failed, name+": installer did not produce "+output.Printable(path))
			continue
		}
		r.Installed = append(r.Installed, name)
	}
}
