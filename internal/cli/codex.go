package cli

import (
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/codex"
	"github.com/thinkthinking/cli/internal/core/output"
)

func newCodexCmd(o *options) *cobra.Command {
	var preset bool
	var authFile, outputFile string
	cmd := &cobra.Command{
		Use: "codex", Short: "Codex config: switch provider, sync ZenMux models, view status",
		Example: `  thinkthinking codex
  thinkthinking codex switch openai
  thinkthinking codex switch zenmux
  thinkthinking codex refresh
  thinkthinking codex models
  thinkthinking codex status`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return launch(cmd, o, "codex", nil) },
	}
	run := func(switching bool) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			for _, k := range []string{"output", "auth-file"} {
				if f := cmd.Flags().Lookup(k); f != nil && f.Changed {
					v := strings.TrimSpace(f.Value.String())
					if v == "" || strings.HasPrefix(v, "-") {
						return output.Newf(output.CodeInvalidInput, "--%s needs a path; prefix filenames starting with '-' with ./", k)
					}
				}
			}
			if switching && len(args) == 0 {
				var extra []string
				if preset {
					extra = append(extra, "--full-access-preset")
				}
				if authFile != "" {
					extra = append(extra, "--auth-file="+authFile)
				}
				return launch(cmd, o, "switch", extra)
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			var result any
			var err error
			if switching {
				result, err = services(cmd).Codex.Auth(ctx, args[0], codex.AuthOptions{FullAccessPreset: preset, AuthFile: authFile})
			} else {
				result, err = services(cmd).Codex.Refresh(ctx, outputFile)
			}
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return services(cmd).Output.Success(result)
		}
	}
	valid := cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs)
	sw := &cobra.Command{Use: "switch [openai|zenmux]", Short: "Switch provider without logging in", Long: `Close Codex before switching; restart it afterward. OpenAI restores a trusted
local auth backup. ZenMux refreshes the catalog and needs ZENMUX_API_KEY at runtime.`, Args: valid, ValidArgs: []string{"openai", "zenmux"}, RunE: run(true)}
	sw.Flags().StringVar(&authFile, "auth-file", "", "Trusted OpenAI backup (default: CODEX_HOME/auth.json.bck)")
	_ = sw.MarkFlagFilename("auth-file", "json", "bck")
	sw.Flags().BoolVar(&preset, "full-access-preset", false, "ZenMux only: disable sandbox and approvals; switching back does not undo this")
	refresh := &cobra.Command{Use: "refresh", Short: "Refresh the ZenMux catalog without switching providers", Args: cobra.NoArgs, RunE: run(false)}
	refresh.Flags().StringVarP(&outputFile, "output", "o", "", "Write the catalog to this file instead of the default path")
	_ = refresh.MarkFlagFilename("output", "json")
	cmd.AddCommand(sw, refresh, &cobra.Command{
		Use: "models", Short: "Browse the live ZenMux models for Codex without writing files", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			result, err := services(cmd).Codex.Models(ctx)
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return services(cmd).Output.Success(result)
		},
	}, &cobra.Command{
		Use: "status", Short: "Inspect the local Codex configuration without contacting ZenMux", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := services(cmd).Codex.Status()
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return services(cmd).Output.Success(result)
		},
	})
	return cmd
}
