package cli

import (
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/claude"
	"github.com/thinkthinking/cli/internal/core/output"
)

func newClaudeCmd(o *options) *cobra.Command {
	var path string
	run := func(cmd *cobra.Command, args []string) error {
		if p := strings.TrimSpace(path); p == "" || strings.HasPrefix(p, "-") {
			return output.New(output.CodeInvalidInput, "--settings-file needs a path; prefix filenames starting with '-' with ./")
		}
		svc := services(cmd)
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
		defer stop()
		var result any
		var err error
		switch cmd.Name() {
		case "status":
			result, err = svc.Claude.Status(path)
		case "models":
			result, err = svc.Claude.Models(ctx)
		case "refresh":
			result, err = svc.Claude.Sync(ctx, path, true)
		default:
			if len(args) == 0 {
				entry := "claude"
				if cmd.Name() == "switch" {
					entry = "claude-switch"
				}
				return launch(cmd, o, entry, []string{"--settings-file=" + path})
			}
			result, err = svc.Claude.Sync(ctx, path, false)
		}
		if err != nil {
			return output.Wrap(err, output.CodeConfigError)
		}
		return svc.Output.Success(result)
	}
	cmd := &cobra.Command{Use: "claude", Aliases: []string{"claude-code"}, Short: "Claude Code config: set up ZenMux, sync the /model picker, view status", Args: cobra.NoArgs, RunE: run,
		Example: `  thinkthinking claude
  thinkthinking claude switch zenmux
  thinkthinking claude refresh
  thinkthinking claude models
  thinkthinking claude status`}
	cmd.PersistentFlags().StringVar(&path, "settings-file", claude.DefaultSettings(), "Claude Code user settings JSON")
	_ = cmd.MarkPersistentFlagFilename("settings-file", "json")
	cmd.AddCommand(&cobra.Command{
		Use: "switch [zenmux]", Short: "Configure ZenMux and sync the /model picker without changing the default",
		Long: `Configure Anthropic Messages and the /model picker (Claude Code 2.1.242+).
New configurations read ZENMUX_API_KEY at runtime via apiKeyHelper instead of
saving credentials, and disable experimental betas, nonessential traffic, and
the attribution header by default. If ZenMux is already set in your shell, use
refresh instead.`,
		ValidArgs: []string{"zenmux"}, Args: cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs), RunE: run,
	}, &cobra.Command{Use: "refresh", Short: "Sync only the /model picker for an existing ZenMux route", Args: cobra.NoArgs, RunE: run},
		&cobra.Command{Use: "models", Short: "Browse the live ZenMux models for Claude Code without writing files", Args: cobra.NoArgs, RunE: run},
		&cobra.Command{Use: "status", Short: "Inspect the local Claude Code configuration without contacting ZenMux", Args: cobra.NoArgs, RunE: run})
	return cmd
}
