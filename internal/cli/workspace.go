package cli

import (
	"bytes"
	"context"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/tui"
)

func launch(cmd *cobra.Command, o *options, entry string, extra []string) error {
	if !o.interactive(cmd) {
		return output.New(output.CodeInvalidInput, "the workspace requires an interactive terminal. Specify a command, e.g. config list")
	}
	run := func(ctx context.Context, args []string) (string, error) {
		// Invoke the same Cobra handlers without spawning a shell or sharing mutable flags.
		sub := NewRootCmd()
		var buf bytes.Buffer
		sub.SetOut(&buf)
		sub.SetErr(&buf)
		sub.SetIn(strings.NewReader(""))
		flags := []string{"--text"}
		if o.config != "" {
			flags = append(flags, "--config="+o.config)
		}
		if o.quiet {
			flags = append(flags, "--quiet")
		}
		if o.verbose {
			flags = append(flags, "--verbose")
		}
		flags = append(flags, args...)
		flags = append(flags, extra...)
		sub.SetArgs(flags)
		err := sub.ExecuteContext(ctx)
		if err != nil {
			_ = output.NewTextWriter(&buf, &buf, "").Error(output.Wrap(err, output.CodeInvalidInput))
		}
		return buf.String(), err
	}
	return tui.Run(cmd.Context(), cmd.InOrStdin(), cmd.ErrOrStderr(), entry, extra, o.noColor || os.Getenv("NO_COLOR") != "", run)
}
