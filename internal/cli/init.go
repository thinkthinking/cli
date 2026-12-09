package cli

import (
	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/config"
	"github.com/thinkthinking/cli/internal/core/output"
)

// newInitCmd 实现 `thinkthinking init [--local]`，创建配置文件。
func newInitCmd() *cobra.Command {
	var local bool
	var force bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a configuration file",
		Long:  `Create ~/.thinkthinking/config.yaml, or use --local for a project config.`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := resolveInitPath(cmd, local)
			if err != nil {
				return output.New(output.CodeConfigError, err.Error())
			}

			created, err := config.CreateFile(path, force)
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}

			data := map[string]any{
				"path":    path,
				"created": created,
			}
			if created {
				data["created_files"] = []string{path}
			} else {
				data["created_files"] = []string{}
				data["note"] = "config file already exists; use --force to overwrite"
			}
			return services(cmd).Output.Success(data)
		},
	}

	cmd.Flags().BoolVar(&local, "local", false, "Create project configuration instead of user configuration")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite an existing configuration file")
	return cmd
}

// resolveInitPath 根据 --local 返回应创建的配置文件路径。
func resolveInitPath(cmd *cobra.Command, local bool) (string, error) {
	explicit, err := cmd.Flags().GetString("config")
	if err != nil {
		return "", err
	}
	if explicit != "" {
		if local {
			return "", output.New(output.CodeInvalidInput, "choose either --config or --local")
		}
		return explicit, nil
	}
	if local {
		return config.ProjectConfigPath(), nil
	}
	return config.UserConfigPath()
}
