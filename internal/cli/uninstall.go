package cli

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/installation"
	"github.com/thinkthinking/cli/internal/core/output"
)

func newUninstallCmd() *cobra.Command {
	var yes, dryRun bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Preview or remove the running native CLI binary",
		Long:  "Preview by default. Pass --yes to remove only the running native binary on macOS or Linux. Configuration, skills and package-manager installs are not removed.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := os.Executable()
			if err != nil {
				return output.Wrap(err, "UNINSTALL_ERROR")
			}
			result, err := installation.Uninstall(path, yes)
			if err != nil {
				return output.New("UNINSTALL_ERROR", err.Error()).WithDetails(map[string]any{"path": path})
			}
			return services(cmd).Output.Success(result)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Confirm removal of the running native binary")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview only (the default)")
	cmd.MarkFlagsMutuallyExclusive("yes", "dry-run")
	return cmd
}
