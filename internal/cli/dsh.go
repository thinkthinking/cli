package cli

import (
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/dsh"
	"github.com/thinkthinking/cli/internal/core/output"
)

func newDSHCmd(o *options) *cobra.Command {
	var opts dsh.Options
	run := func(cmd *cobra.Command, args []string) error {
		path := strings.TrimSpace(opts.PatchFile)
		if path == "" || strings.HasPrefix(path, "-") {
			return output.New(output.CodeInvalidInput, "--patch-file needs a path; prefix filenames starting with '-' with ./")
		}
		// Like Codex, `refresh` is a direct command; the long alias with no
		// provider opens a preview screen instead of modifying a live file.
		if len(args) == 0 && cmd.CalledAs() != "refresh" {
			entry := "dsh"
			if cmd.Name() != "dsh" {
				entry += "-" + cmd.Name()
			}
			var extra []string
			if opts.DryRun {
				extra = append(extra, "--dry-run")
			}
			if cmd.Flags().Changed("patch-file") {
				extra = append(extra, "--patch-file="+opts.PatchFile)
			}
			return launch(cmd, o, entry, extra)
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
		defer stop()
		opts.ModelsOnly = cmd.Name() == "refresh"
		result, err := services(cmd).DSH.Sync(ctx, opts)
		if err != nil {
			return output.Wrap(err, output.CodeConfigError)
		}
		return services(cmd).Output.Success(result)
	}
	cmd := &cobra.Command{
		Use: "dsh", Aliases: []string{"deepseek-harness"}, Short: "Manage ZenMux models for DeepSeek Harness",
		Example: `  thinkthinking dsh
  thinkthinking dsh switch zenmux --dry-run
  thinkthinking dsh switch zenmux
  thinkthinking dsh refresh`,
		Args: cobra.NoArgs, RunE: run,
	}
	cmd.PersistentFlags().BoolVar(&opts.DryRun, "dry-run", false, "Download and validate without writing files")
	cmd.PersistentFlags().StringVar(&opts.PatchFile, "patch-file", dsh.DefaultPatch, "DeepSeek Harness profile patch")
	valid := cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs)
	cmd.AddCommand(&cobra.Command{
		Use: "switch [zenmux]", Aliases: []string{"auth"}, Short: "Configure ZenMux and refresh models without changing the default model",
		Long: `Configure Anthropic Messages and refresh the ZenMux model list. DeepSeek Harness
needs ZENMUX_API_KEY at runtime. Only the key reference is saved.`,
		ValidArgs: []string{"zenmux"}, Args: valid, RunE: run,
	}, &cobra.Command{
		Use: "refresh [zenmux]", Aliases: []string{"refresh-models"}, Short: "Replace only the model list of an existing ZenMux provider",
		ValidArgs: []string{"zenmux"}, Args: valid, RunE: run,
	})
	return cmd
}
