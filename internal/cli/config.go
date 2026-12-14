package cli

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/config"
	"github.com/thinkthinking/cli/internal/core/output"
)

// newConfigCmd 实现 `thinkthinking config path|get|set|list`。
func newConfigCmd(o *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage user and project settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if o.interactive(cmd) || o.json || o.pretty {
				return launch(cmd, o, "settings", nil)
			}
			cmd.SetOut(cmd.ErrOrStderr())
			return cmd.Help()
		},
	}
	cmd.AddCommand(newConfigPathCmd(), newConfigGetCmd(), newConfigSetCmd(), newConfigListCmd())
	return cmd
}

// newConfigPathCmd 输出用户配置文件路径（无论是否存在）。
func newConfigPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Show configuration paths and load status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := resolveInitPath(cmd, false)
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			data := map[string]any{
				"path":   path,
				"exists": config.FileExists(path),
			}
			if services(cmd).ConfigLoad != nil && len(services(cmd).ConfigLoad.LoadedFiles) > 0 {
				data["loaded_files"] = services(cmd).ConfigLoad.LoadedFiles
			}
			return services(cmd).Output.Success(data)
		},
	}
}

// newConfigGetCmd 读取单个配置项。
func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "get <key>",
		Short:             "Read a setting by dotted key",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeConfigKey,
		RunE: func(cmd *cobra.Command, args []string) error {
			key := strings.TrimSpace(args[0])
			if key == "" {
				return output.New(output.CodeInvalidInput, "key is required")
			}
			if services(cmd).ConfigErr != nil {
				return output.Wrap(services(cmd).ConfigErr, output.CodeConfigError)
			}

			val := services(cmd).ConfigLoad.K.Get(key)
			return services(cmd).Output.Success(map[string]any{
				"key":   key,
				"value": val,
			})
		},
	}
}

// newConfigSetCmd 写入单个配置项到目标文件。
func newConfigSetCmd() *cobra.Command {
	var local bool
	cmd := &cobra.Command{
		Use:               "set <key> <value>",
		Short:             "Write a setting by dotted key",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeConfigKey,
		RunE: func(cmd *cobra.Command, args []string) error {
			key := strings.TrimSpace(args[0])
			value := args[1]
			if key == "" {
				return output.New(output.CodeInvalidInput, "key is required")
			}

			path, err := resolveInitPath(cmd, local)
			if err != nil {
				return output.New(output.CodeConfigError, err.Error())
			}
			if err := config.SetValue(path, key, value); err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return services(cmd).Output.Success(map[string]any{
				"key":     key,
				"updated": true,
				"path":    path,
			})
		},
	}
	cmd.Flags().BoolVar(&local, "local", false, "Write to the project configuration")
	return cmd
}

// newConfigListCmd 输出完整配置，敏感字段脱敏。
func newConfigListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List settings with sensitive values redacted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if services(cmd).ConfigErr != nil {
				return output.Wrap(services(cmd).ConfigErr, output.CodeConfigError)
			}

			// 以结构化（嵌套）形式输出，敏感字段脱敏。
			cfg := services(cmd).Config
			data := map[string]any{
				"wechat": map[string]any{
					"app_id":         cfg.WeChat.AppID,
					"app_secret":     config.MaskSensitive(cfg.WeChat.AppSecret),
					"access_token":   config.MaskSensitive(cfg.WeChat.AccessToken),
					"default_author": cfg.WeChat.DefaultAuthor,
					"default_theme":  cfg.WeChat.DefaultTheme,
				},
				"output": map[string]any{
					"pretty": cfg.Output.Pretty,
					"quiet":  cfg.Output.Quiet,
				},
			}
			return services(cmd).Output.Success(data)
		},
	}
}
