// Package cli binds commands to the shared application services.
package cli

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/app"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/version"
	"golang.org/x/term"
)

type options struct {
	config, trace                                        string
	json, text, pretty, quiet, noColor, verbose, version bool
}
type servicesKey struct{}

func services(cmd *cobra.Command) *app.Container {
	return cmd.Context().Value(servicesKey{}).(*app.Container)
}
func terminal(v any) bool { f, ok := v.(*os.File); return ok && term.IsTerminal(int(f.Fd())) }
func (o *options) machine(out io.Writer) bool {
	return o.json || o.pretty || (!o.text && !terminal(out))
}
func (o *options) interactive(cmd *cobra.Command) bool {
	return os.Getenv("TERM") != "dumb" && !o.machine(cmd.OutOrStdout()) && terminal(cmd.InOrStdin()) && terminal(cmd.OutOrStdout()) && terminal(cmd.ErrOrStderr())
}
func (o *options) color() bool {
	return !o.noColor && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
}
func (o *options) writer(out, diag io.Writer, command string) output.OutputWriter {
	if o.machine(out) {
		return output.NewJSONWriter(out, o.pretty)
	}
	if command != "version" && o.color() && terminal(out) {
		return output.NewTerminalWriter(out, diag, command, terminal(diag))
	}
	return output.NewTextWriter(out, diag, command)
}
func NewRootCmd() *cobra.Command { return newRoot(&options{}) }
func newRoot(o *options) *cobra.Command {
	root := &cobra.Command{Use: "thinkthinking", Short: "WeChat, providers and agent skills", Long: `Convert articles, create WeChat drafts, install agent skills, and manage providers for Codex, Claude Code and DeepSeek Harness.

Run without arguments in a terminal for the interactive workspace.
Direct commands print readable results. Pipe stdout or pass --json for automation.`, Example: `  thinkthinking
  thinkthinking convert article.md --preview
  thinkthinking codex switch openai
  thinkthinking claude switch zenmux
  thinkthinking dsh switch zenmux
  thinkthinking skills
  thinkthinking doctor
  thinkthinking upgrade --check
  thinkthinking --json config list`, SilenceErrors: true, SilenceUsage: true, Args: cobra.NoArgs,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			c := app.New(app.Options{ConfigPath: o.config, Pretty: o.pretty, Quiet: o.quiet, Verbose: o.verbose, Stdout: cmd.OutOrStdout(), Stderr: cmd.ErrOrStderr()})
			name := cmd.Name()
			if cmd.HasParent() {
				switch cmd.Parent().Name() {
				case "claude", "dsh", "codex":
					parent := cmd.Parent().Name()
					if name == "status" || name == "models" {
						name = parent + "-" + name
					} else if parent != "codex" {
						name = parent
					}
				case "skills":
					if name == "list" || name == "install" {
						name = "skills"
					} else {
						name = "skills-" + name
					}
				}
			}
			if o.version {
				name = "version"
			}
			c.Output = o.writer(cmd.OutOrStdout(), cmd.ErrOrStderr(), name)
			cmd.SetContext(context.WithValue(cmd.Context(), servicesKey{}, c))
		}, RunE: func(cmd *cobra.Command, args []string) error {
			if o.version {
				return services(cmd).Output.Success(version.Get())
			}
			if o.interactive(cmd) {
				return launch(cmd, o, "home", nil)
			}
			if o.json || o.pretty {
				return output.New(output.CodeInvalidInput, "specify a command, e.g. thinkthinking --json config list")
			}
			cmd.SetOut(cmd.ErrOrStderr())
			return cmd.Help()
		}}
	root.SetIn(os.Stdin)
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	f := root.PersistentFlags()
	f.BoolVar(&o.json, "json", false, "Return a JSON envelope (automatic when stdout is redirected)")
	f.BoolVar(&o.text, "text", false, "Return readable text even when piping")
	f.BoolVar(&o.pretty, "pretty", false, "Return indented JSON (implies --json)")
	f.StringVar(&o.config, "config", "", "Use this configuration file")
	f.BoolVar(&o.quiet, "quiet", false, "Suppress nonessential diagnostics")
	f.BoolVar(&o.noColor, "no-color", false, "Disable color in terminal output and the workspace")
	f.BoolVar(&o.verbose, "verbose", false, "Enable debug logging")
	f.StringVar(&o.trace, "trace-id", "", "Caller trace ID (reserved)")
	_ = root.MarkPersistentFlagFilename("config", "yaml", "yml")
	root.MarkFlagsMutuallyExclusive("text", "json")
	root.MarkFlagsMutuallyExclusive("text", "pretty")
	root.Flags().BoolVarP(&o.version, "version", "v", false, "Show build information")
	root.AddCommand(newInitCmd(), newConfigCmd(o), newWeChatCmd(o), newCodexCmd(o), newDSHCmd(o), newClaudeCmd(o), newSkillsCmd(o), newUpgradeCmd(o), newDoctorCmd(o), newUninstallCmd(), newConvertCmd(), newDraftCmd(), &cobra.Command{Use: "tui", Short: "Open the interactive workspace", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error { return launch(cmd, o, "home", nil) }})
	root.AddGroup(&cobra.Group{ID: "work", Title: "Workflows:"}, &cobra.Group{ID: "manage", Title: "Configuration and tools:"})
	for _, cmd := range root.Commands() {
		switch cmd.Name() {
		case "tui", "wechat", "convert", "draft", "codex", "dsh", "claude", "skills":
			cmd.GroupID = "work"
		default:
			cmd.GroupID = "manage"
		}
	}
	root.SetHelpCommandGroupID("manage")
	root.SetCompletionCommandGroupID("manage")
	return root
}
func Execute() int { return execute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr) }
func execute(args []string, in io.Reader, out, diag io.Writer) int {
	o := &options{}
	root := newRoot(o)
	root.SetArgs(args)
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(diag)
	if err := root.Execute(); err != nil {
		// Cobra may reject an unknown command before parsing its output flags.
		for _, a := range args {
			if a == "--" {
				break
			}
			k, v, has := strings.Cut(a, "=")
			on := !has || v == "true"
			switch k {
			case "--json":
				o.json = on
			case "--pretty":
				o.pretty = on
			case "--text":
				o.text = on
			case "--no-color":
				o.noColor = on
			}
		}
		_ = o.writer(out, diag, "").Error(output.Wrap(err, output.CodeInvalidInput))
		return 1
	}
	return 0
}
