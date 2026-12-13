package cli

import "github.com/spf13/cobra"

func newWeChatCmd(o *options) *cobra.Command {
	return &cobra.Command{
		Use: "wechat", Short: "Open the WeChat publishing workspace",
		Example: `  thinkthinking wechat
  thinkthinking convert article.md --preview
  thinkthinking draft article.md --title "Field notes" --author Alex --cover cover.jpg`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if o.interactive(cmd) || o.json || o.pretty {
				return launch(cmd, o, "wechat", nil)
			}
			cmd.SetOut(cmd.ErrOrStderr())
			return cmd.Help()
		},
	}
}
