package cli

import (
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/core/skills"
)

func newSkillsCmd(o *options) *cobra.Command {
	cmd := &cobra.Command{Use: "skills", Short: "Browse, install and maintain agent skills", Args: cobra.NoArgs,
		Example: `  thinkthinking skills
  thinkthinking skills list
  thinkthinking skills installed
  thinkthinking skills install --scope project vibe-writing frontend-design`,
		RunE: func(cmd *cobra.Command, args []string) error { return launch(cmd, o, "skills", nil) },
	}
	list := &cobra.Command{Use: "list", Short: "Read the latest skills catalog", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		catalog, err := skills.Load(cmd.Context())
		if err != nil {
			return output.Wrap(err, output.CodeConfigError)
		}
		return services(cmd).Output.Success(catalog)
	}}
	var scope string
	var all bool
	install := &cobra.Command{Use: "install [name...]", Short: "Install universal skills and link them to Claude Code", ValidArgsFunction: completeCatalogSkills, RunE: func(cmd *cobra.Command, args []string) error {
		if all == (len(args) > 0) || (scope != skills.Project && scope != skills.Global) {
			return output.New(output.CodeInvalidInput, "specify --scope project|global and either skill names or --all")
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
		defer stop()
		progress := !o.quiet && o.interactive(cmd)
		if progress {
			output.Progress(cmd.ErrOrStderr(), o.color(), "›", "Preparing skills…")
		}
		catalog, err := skills.Load(ctx)
		if err != nil {
			return output.Wrap(err, output.CodeConfigError)
		}
		if all {
			for _, g := range catalog.Groups {
				for _, e := range g.Skills {
					args = append(args, e.Name)
				}
			}
		}
		plan, err := catalog.Prepare(ctx, args)
		if err != nil {
			return output.Wrap(err, output.CodeInvalidInput)
		}
		report, err := plan.Start(scope)
		if err != nil {
			return output.Wrap(err, output.CodeConfigError)
		}
		for i, target := range plan.Targets {
			if ctx.Err() != nil {
				break
			}
			if progress {
				label := fmt.Sprintf("[%d/%d]", i+1, len(plan.Targets))
				output.Progress(cmd.ErrOrStderr(), o.color(), label, "Installing "+target.Name)
			}
			report.Run(ctx, target)
		}
		if len(report.Failed) > 0 || ctx.Err() != nil {
			return output.New("SKILL_INSTALL_ERROR", "skill installation incomplete").WithDetails(map[string]any{
				"path": report.Path, "claude_path": report.ClaudePath,
				"installed": report.Installed, "failed": report.Failed, "cancelled": ctx.Err() != nil,
			})
		}
		return services(cmd).Output.Success(report)
	}}
	addScopeFlag(install, &scope, "Destination: project or global")
	install.Flags().BoolVar(&all, "all", false, "Install all catalog entries, including bundles")
	cmd.AddCommand(list, install, newInstalledSkillsCmd(), newSkillMaintenanceCmd(o, true), newSkillMaintenanceCmd(o, false))
	return cmd
}
