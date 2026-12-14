package skills

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/thinkthinking/cli/internal/core/output"
)

type Report struct {
	Scope string `json:"scope"`
	Destinations
	Installed []string `json:"installed"`
	Failed    []string `json:"failed,omitempty"`
	Skipped   []string `json:"duplicates_skipped,omitempty"`
}

func (p Plan) Start(scope string) (*Report, error) {
	dirs, err := Destination(scope)
	if err != nil {
		return nil, err
	}
	if _, err := exec.LookPath("npx"); err != nil {
		return nil, errors.New("npx not found; install Node.js 22.20+ with npm first")
	}
	return &Report{Scope: scope, Destinations: dirs, Skipped: p.Skipped, Installed: []string{}}, nil
}

func (t Target) args(scope string) []string {
	// With two distinct destinations, skills defaults to symlinking Claude
	// Code to the universal directory. --copy would disable that behavior.
	a := []string{"--yes", "skills@1.10.1", "add", t.Source, "--agent", "universal", "claude-code", "--yes"}
	if scope == Global {
		a = append(a, "--global")
	}
	return append(append(a, "--skill"), t.Members...)
}

// Match skills' directory naming for the characters allowed by namePattern.
var hyphens = regexp.MustCompile(`-+`)

func (d Destinations) skillDirs(name string) (string, string) {
	name = strings.TrimRight(hyphens.ReplaceAllString(strings.ToLower(name), "-"), "-")
	return filepath.Join(d.Path, name), filepath.Join(d.ClaudePath, name)
}

// Compare resolved directories so Windows junctions and symlinked parent
// directories work too. A fallback copy must not count as a link.
func sameDir(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil || !first.IsDir() {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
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
	r.run(ctx, t, false)
}

type installJSON struct{ bytes.Buffer }

func (b *installJSON) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 512<<10 {
		return 0, errors.New("skill installer response too large")
	}
	return b.Buffer.Write(p)
}

func (r *Report) run(ctx context.Context, t Target, confirmResult bool) {
	if len(t.Members) == 0 {
		r.Failed = append(r.Failed, t.Name+": no skills selected")
		return
	}
	// skills --yes may remove an existing Claude directory before linking.
	// Skip conflicts individually, without changing the reviewed bundle.
	members := make([]string, 0, len(t.Members))
	for _, name := range t.Members {
		source, link := r.skillDirs(name)
		if _, err := os.Lstat(link); err != nil && !os.IsNotExist(err) {
			r.Failed = append(r.Failed, name+": "+output.Printable(err.Error()))
			continue
		} else if err == nil && !sameDir(source, link) {
			r.Failed = append(r.Failed, name+": refusing to replace existing Claude Code skill at "+output.Printable(link))
			continue
		}
		members = append(members, name)
	}
	if len(members) == 0 {
		return
	}
	t.Members = members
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
	args := append([]string{"--prefix", prefix}, t.args(r.Scope)...)
	if confirmResult {
		// Insert the flag before the final --skill selector list.
		pos := len(args) - len(t.Members) - 1
		args = append(append(append([]string{}, args[:pos]...), "--json"), args[pos:]...)
	}
	cmd := npxCommand(ctx, args)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "GIT_TERMINAL_PROMPT=0", "DISABLE_TELEMETRY=1", "npm_config_update_notifier=false")
	var log tail
	var verified installJSON
	cmd.Stdout, cmd.Stderr = &log, &log
	if confirmResult {
		cmd.Stdout = &verified
	}
	if err := cmd.Run(); err != nil {
		detail := strings.Join(strings.Fields(output.Printable(ansi.Strip(string(log)))), " ")
		if ctx.Err() != nil {
			err = ctx.Err()
			detail = ""
		} else if confirmResult {
			detail = "pinned skills installer did not complete the update"
		}
		r.Failed = append(r.Failed, fmt.Sprintf("%s: %v %s", t.Name, err, ansi.TruncateLeft(detail, max(0, ansi.StringWidth(detail)-320), "…")))
		return
	}
	if confirmResult {
		var results []struct{ Name, Status string }
		if json.Unmarshal(verified.Bytes(), &results) != nil || len(results) != 1 || results[0].Name != t.Name || results[0].Status != "installed" {
			r.Failed = append(r.Failed, t.Name+": skills installer did not confirm updating this skill")
			return
		}
	}
	// URL bundles can match only a subset and still exit zero.
	for _, name := range t.Members {
		source, link := r.skillDirs(name)
		path := filepath.Join(source, "SKILL.md")
		if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
			r.Failed = append(r.Failed, name+": installer did not produce "+output.Printable(path))
			continue
		}
		if !sameDir(source, link) {
			r.Failed = append(r.Failed, name+": installed in .agents but missing or incorrect Claude Code symlink at "+output.Printable(link))
			continue
		}
		r.Installed = append(r.Installed, name)
	}
}
