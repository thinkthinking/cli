package cli

import (
	"os"
	"os/signal"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/core/skills"
)

func addScopeFlag(cmd *cobra.Command, scope *string, description string) {
	cmd.Flags().StringVar(scope, "scope", "", description)
	_ = cmd.RegisterFlagCompletionFunc("scope", enumCompletion(skills.Project, skills.Global))
}

func newInstalledSkillsCmd() *cobra.Command {
	var scope string
	cmd := &cobra.Command{
		Use: "installed", Short: "List installed skills and Claude Code link status", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scopes := []string{skills.Project, skills.Global}
			if cmd.Flags().Changed("scope") {
				if !validScope(scope) {
					return output.New(output.CodeInvalidInput, "--scope must be project or global")
				}
				scopes = []string{scope}
			}
			result := make([]skills.Inventory, 0, len(scopes))
			for _, scope := range scopes {
				inv, err := skills.ListInstalled(scope)
				if err != nil {
					return output.Wrap(err, output.CodeConfigError)
				}
				result = append(result, inv)
			}
			return services(cmd).Output.Success(map[string]any{"scopes": result})
		},
	}
	addScopeFlag(cmd, &scope, "Choose project or global (default: show both)")
	return cmd
}

func validScope(scope string) bool { return scope == skills.Project || scope == skills.Global }

func newSkillMaintenanceCmd(o *options, updating bool) *cobra.Command {
	var scope string
	var yes, dryRun bool
	cmd := &cobra.Command{Args: cobra.MinimumNArgs(1), ValidArgsFunction: completeInstalledSkills}
	if updating {
		cmd.Use = "update <name...>"
		cmd.Short = "Refresh named installed skills from their recorded sources"
	} else {
		cmd.Use = "remove <name...>"
		cmd.Short = "Preview or remove tracked skills and matching Claude Code links"
		cmd.Long = "Preview by default. Pass --yes to remove these exact tracked skills in the selected scope. Independent copies and other agent directories are not touched."
		cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Confirm removal of the listed skills")
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show the plan without changing files")
	if !updating {
		cmd.MarkFlagsMutuallyExclusive("yes", "dry-run")
	}
	addScopeFlag(cmd, &scope, "Required scope: project or global")
	cmd.RunE = func(cmd *cobra.Command, names []string) error {
		if !validScope(scope) {
			return output.New(output.CodeInvalidInput, "specify --scope project or --scope global")
		}
		plan, err := skills.PlanMaintenance(scope, names, updating)
		if err != nil {
			return output.Wrap(err, "SKILL_MAINTENANCE_ERROR")
		}
		if dryRun || (!updating && !yes) {
			hint := "run again without --dry-run to refresh these skills"
			if !updating {
				hint = "run again with --yes to remove these skills"
				if scope == skills.Global {
					hint += "; global locks cannot verify whether the files were locally edited"
				}
			}
			return services(cmd).Output.Success(map[string]any{"status": "preview", "plan": plan, "hint": hint})
		}
		if !updating {
			if err := plan.Remove(); err != nil {
				return output.Wrap(err, "SKILL_MAINTENANCE_ERROR")
			}
			return services(cmd).Output.Success(map[string]any{"status": "removed", "scope": scope, "removed": names, "lock_file": plan.LockFile})
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
		defer stop()
		if !o.quiet && o.interactive(cmd) {
			output.Progress(cmd.ErrOrStderr(), o.color(), "›", "Refreshing skills from recorded sources…")
		}
		result, err := plan.Update(ctx)
		if err != nil {
			return output.Wrap(err, "SKILL_MAINTENANCE_ERROR")
		}
		if len(result.Failed) > 0 || ctx.Err() != nil {
			return output.New("SKILL_MAINTENANCE_ERROR", "skill update incomplete").WithDetails(map[string]any{
				"scope": scope, "updated": result.Installed, "failed": result.Failed, "cancelled": ctx.Err() != nil,
			})
		}
		return services(cmd).Output.Success(map[string]any{"status": "refreshed", "scope": scope, "updated": result.Installed, "lock_file": plan.LockFile})
	}
	return cmd
}
