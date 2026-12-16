package cli

import (
	"os"
	"os/signal"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/core/upgrade"
	"github.com/thinkthinking/cli/internal/version"
)

func newUpgradeCmd(o *options) *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:     "upgrade",
		Aliases: []string{"update"},
		Short:   "Update this CLI to the latest stable release",
		Long:    "Update the running native installation from GitHub Releases on macOS or Linux.\nUse --check to compare versions without installing anything. For package-managed installations, use the original package manager.",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			if !o.quiet && o.interactive(cmd) {
				output.Progress(cmd.ErrOrStderr(), o.color(), "›", "Checking GitHub Releases…")
			}
			result, err := upgrade.Run(ctx, version.Version, check)
			if err != nil {
				return output.Wrap(err, output.CodeUpgradeError)
			}
			return services(cmd).Output.Success(result)
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "Check for an update without downloading or replacing the executable")
	return cmd
}
