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
		if len(args) == 0 && cmd.Name() != "refresh" {
			entry := "dsh"
			if cmd.Name() == "switch" {
				entry = "dsh-switch"
			}
			var extra []string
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
		Use: "dsh", Short: "DeepSeek Harness config: set up ZenMux, sync models, view status",
		Example: `  thinkthinking dsh
  thinkthinking dsh switch zenmux
  thinkthinking dsh refresh
  thinkthinking dsh models
  thinkthinking dsh status`,
		Args: cobra.NoArgs, RunE: run,
	}
	cmd.PersistentFlags().StringVar(&opts.PatchFile, "patch-file", dsh.DefaultPatch, "DeepSeek Harness profile patch")
	_ = cmd.MarkPersistentFlagFilename("patch-file", "yaml", "yml")
	valid := cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs)
	cmd.AddCommand(&cobra.Command{
		Use: "switch [zenmux]", Short: "Configure ZenMux and refresh models without changing the default model",
		Long: `Configure Anthropic Messages and refresh the ZenMux model list. DeepSeek Harness
needs ZENMUX_API_KEY at runtime. Only the key reference is saved.`,
		ValidArgs: []string{"zenmux"}, Args: valid, RunE: run,
	}, &cobra.Command{
		Use: "refresh", Short: "Replace only the model list of an existing ZenMux provider",
		Args: cobra.NoArgs, RunE: run,
	}, &cobra.Command{
		Use: "models", Short: "Browse the live ZenMux models for DeepSeek Harness without writing files", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			result, err := services(cmd).DSH.Models(ctx)
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return services(cmd).Output.Success(result)
		},
	}, &cobra.Command{
		Use: "status", Short: "Inspect the local DeepSeek Harness configuration without contacting ZenMux", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := strings.TrimSpace(opts.PatchFile)
			if path == "" || strings.HasPrefix(path, "-") {
				return output.New(output.CodeInvalidInput, "--patch-file needs a path; prefix filenames starting with '-' with ./")
			}
			result, err := services(cmd).DSH.Status(path)
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return services(cmd).Output.Success(result)
		},
	})
	return cmd
}
