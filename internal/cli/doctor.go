package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/dsh"
	"github.com/thinkthinking/cli/internal/core/installation"
	"github.com/thinkthinking/cli/internal/version"
	"golang.org/x/mod/semver"
)

type doctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

func newDoctorCmd(o *options) *cobra.Command {
	return &cobra.Command{
		Use: "doctor", Short: "Check local installation, configuration and optional dependencies", Args: cobra.NoArgs,
		Long: "Inspect the local environment without network requests or repairs. Missing optional dependencies are reported as warnings, and credentials are never printed.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			checks := []doctorCheck{}
			path, _ := os.Executable()
			loc, _, err := installation.Inspect(path)
			if err == nil {
				checks = append(checks, doctorCheck{Name: "executable", Status: "ok", Path: loc.Path, Message: "Installation channel: " + loc.Channel})
				path = loc.Path
			} else {
				checks = append(checks, doctorCheck{Name: "executable", Status: "warning", Message: "Could not inspect the running executable"})
			}
			entries := pathExecutables()
			launcher := ""
			if len(entries) != 0 {
				launcher = entries[0]
			}
			message := "The running CLI is the first executable on PATH"
			pathState := "ok"
			switch {
			case len(entries) > 1:
				pathState, message = "warning", "Multiple CLI entry points on PATH; the shell normally uses the first"
			case len(entries) == 0:
				pathState, message = "warning", "No thinkthinking entry point found on PATH"
			case !sameExecutable(path, launcher) && loc.Channel != "npm":
				pathState, message = "warning", "The first CLI on PATH differs from the running executable"
			case !sameExecutable(path, launcher):
				message = "PATH selects a launcher; the running executable is inside the npm package"
			}
			checks = append(checks, doctorCheck{Name: "path", Status: pathState, Message: message, Path: launcher})
			checks = append(checks, nodeCheck(cmd.Context()), toolCheck("npm", "npm"), toolCheck("npx", "npx"), toolCheck("git", "git"))
			s := services(cmd)
			if s.ConfigErr != nil || s.ConfigLoad == nil {
				// Parser details can quote configuration contents, so never echo them.
				checks = append(checks, doctorCheck{Name: "configuration", Status: "warning", Message: "Could not load settings; check the file path, permissions and YAML", Path: o.config})
			} else {
				message := "Loaded local configuration"
				if len(s.ConfigLoad.LoadedFiles) == 0 {
					message = "No settings file found; using defaults and environment"
				}
				checks = append(checks, doctorCheck{Name: "configuration", Status: "ok", Message: message})
			}
			wx := s.Config.WeChat
			if strings.TrimSpace(wx.AccessToken) != "" || (strings.TrimSpace(wx.AppID) != "" && strings.TrimSpace(wx.AppSecret) != "") {
				checks = append(checks, doctorCheck{Name: "wechat", Status: "ok", Message: "Draft credentials are configured (not tested)"})
			} else {
				checks = append(checks, doctorCheck{Name: "wechat", Status: "info", Message: "Draft credentials are not configured; Markdown conversion does not need them"})
			}
			codexStatus, codexErr := s.Codex.Status()
			claudeStatus, claudeErr := s.Claude.Status("")
			dshStatus, dshErr := s.DSH.Status(dsh.DefaultPatch)
			checks = append(checks,
				localConfigCheck("codex", codexStatus.ConfigFile, codexStatus.ConfigState, codexErr),
				localConfigCheck("claude", claudeStatus.ConfigFile, claudeStatus.ConfigState, claudeErr),
				localConfigCheck("dsh", dshStatus.ConfigFile, dshStatus.ConfigState, dshErr))
			warnings := 0
			for _, check := range checks {
				if check.Status == "warning" {
					warnings++
				}
			}
			var loaded []string
			if s.ConfigLoad != nil {
				loaded = s.ConfigLoad.LoadedFiles
			}
			return s.Output.Success(map[string]any{
				"version": version.Get().Version, "platform": runtime.GOOS + "/" + runtime.GOARCH,
				"checks": checks, "warnings": warnings, "path_entries": entries,
				"loaded_config_files": append([]string{}, loaded...),
			})
		},
	}
}

func localConfigCheck(name, path, state string, err error) doctorCheck {
	check := doctorCheck{Name: name, Path: path, Status: "warning", Message: "Could not read local configuration; see " + name + " status"}
	if err == nil && state == "readable" {
		check.Status, check.Message = "ok", "Local configuration is readable"
	} else if err == nil && state == "missing" {
		check.Status, check.Message = "info", "Optional local configuration not found"
	}
	return check
}

func pathExecutables() []string {
	first, firstErr := exec.LookPath("thinkthinking")
	found := []string{}
	if firstErr == nil && filepath.IsAbs(first) {
		found = append(found, first)
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		path, err := exec.LookPath(filepath.Join(dir, "thinkthinking"))
		if err == nil && !slices.Contains(found, path) {
			found = append(found, path)
		}
	}
	return found
}

func sameExecutable(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

func toolCheck(name, executable string) doctorCheck {
	path, err := exec.LookPath(executable)
	if err != nil {
		return doctorCheck{Name: name, Status: "warning", Message: "Not found on PATH; needed for skill installation"}
	}
	return doctorCheck{Name: name, Status: "ok", Path: path, Message: "Available on PATH"}
}

var nodeVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+(?:-[A-Za-z0-9.-]+)?$`)

type probeBuffer struct{ bytes.Buffer }

func (b *probeBuffer) Write(p []byte) (int, error) {
	// Drain unusually noisy output without retaining it or exposing its contents.
	if b.Len() <= 1024 {
		_, _ = b.Buffer.Write(p[:min(len(p), 1025-b.Len())])
	}
	return len(p), nil
}

func nodeCheck(ctx context.Context) doctorCheck {
	check := toolCheck("node", "node")
	if check.Path == "" {
		return check
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, check.Path, "--version")
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(), "NODE_OPTIONS=")
	var data probeBuffer
	cmd.Stdout = &data
	err := cmd.Run()
	v := strings.TrimSpace(data.String())
	if err != nil || !nodeVersion.MatchString(v) || !semver.IsValid(v) {
		check.Status, check.Message = "warning", "Could not verify the Node.js version"
		return check
	}
	check.Version = strings.TrimPrefix(v, "v")
	if semver.Compare(v, "v22.20.0") < 0 {
		check.Status, check.Message = "warning", "Skill installation needs Node.js 22.20.0 or later"
	} else {
		check.Message = "Meets the skill installer version requirement"
	}
	return check
}
