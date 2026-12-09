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
	var dry, preset bool
	var authFile, outputFile string
	extra := func(cmd *cobra.Command) []string {
		var flags []string
		if dry {
			flags = append(flags, "--dry-run")
		}
		if preset {
			flags = append(flags, "--full-access-preset")
		}
		for _, k := range []string{"output", "auth-file"} {
			if f := cmd.Flags().Lookup(k); f != nil && f.Changed {
				flags = append(flags, "--"+k+"="+f.Value.String())
			}
		}
		return flags
	}
	cmd := &cobra.Command{Use: "codex", Short: "Manage Codex providers and model catalogs", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error { return launch(cmd, o, "codex", extra(cmd)) }}
	cmd.PersistentFlags().BoolVar(&dry, "dry-run", false, "Validate changes without replacing live files")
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
			if len(args) == 0 && (switching || cmd.CalledAs() == "refresh-models") {
				entry := "refresh"
				if switching {
					entry = "switch"
				}
				return launch(cmd, o, entry, extra(cmd))
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			var result any
			var err error
			if switching {
				result, err = services(cmd).Codex.Auth(ctx, args[0], codex.AuthOptions{DryRun: dry, FullAccessPreset: preset, AuthFile: authFile})
			} else {
				result, err = services(cmd).Codex.Refresh(ctx, outputFile, dry)
			}
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return services(cmd).Output.Success(result)
		}
	}
	valid := cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs)
	sw := &cobra.Command{Use: "switch [openai|zenmux]", Aliases: []string{"auth"}, Short: "Switch provider without logging in", Long: `Close Codex before switching; restart it afterward. OpenAI restores a trusted
local auth backup. ZenMux refreshes the catalog and needs ZENMUX_API_KEY at runtime.
Use --dry-run to review the operation without changing live files.`, Args: valid, ValidArgs: []string{"openai", "zenmux"}, RunE: run(true)}
	sw.Flags().StringVar(&authFile, "auth-file", "", "Trusted OpenAI backup (default: CODEX_HOME/auth.json.bck)")
	sw.Flags().BoolVar(&preset, "full-access-preset", false, "ZenMux only: disable sandbox and approvals; switching back does not undo this")
	refresh := &cobra.Command{Use: "refresh [zenmux]", Aliases: []string{"refresh-models"}, Short: "Refresh the ZenMux catalog without switching providers", Args: valid, ValidArgs: []string{"zenmux"}, RunE: run(false)}
	refresh.Flags().StringVarP(&outputFile, "output", "o", "", "Write the catalog to this file instead of the default path")
	cmd.AddCommand(sw, refresh)
	return cmd
}
