package cli

import "github.com/spf13/cobra"

func newWeChatCmd(o *options) *cobra.Command {
	cmd := &cobra.Command{Use: "wechat", Short: "WeChat tools (also available as convert and draft)", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if o.interactive(cmd) || o.json || o.pretty {
			return launch(cmd, o, "wechat", nil)
		}
		cmd.SetOut(cmd.ErrOrStderr())
		return cmd.Help()
	}}
	cmd.AddCommand(newWeChatConvertCmd(), newWeChatPostCmd())
	return cmd
}
