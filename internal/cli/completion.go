package cli

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/config"
	"github.com/thinkthinking/cli/internal/core/skills"
	"github.com/thinkthinking/cli/internal/core/wechat"
)

func enumCompletion(values ...string) cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
		return suggestions(values, nil, prefix)
	}
}

func suggestions(values, skip []string, prefix string) ([]string, cobra.ShellCompDirective) {
	var found []string
	for _, name := range values {
		if strings.HasPrefix(name, prefix) && !slices.Contains(skip, name) {
			found = append(found, name)
		}
	}
	return found, cobra.ShellCompDirectiveNoFileComp
}

func completeCatalogSkills(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	if all, _ := cmd.Flags().GetBool("all"); all {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	catalog, err := skills.ForCompletion()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, group := range catalog.Groups {
		for _, entry := range group.Skills {
			names = append(names, entry.Name)
		}
	}
	return suggestions(names, args, prefix)
}

func completeInstalledSkills(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	scope, _ := cmd.Flags().GetString("scope")
	if scope == "" {
		scope = skills.Project
	}
	inv, err := skills.ListInstalled(scope)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, skill := range inv.Skills {
		if skill.Tracked && (skill.ClaudeState == "linked" || skill.ClaudeState == "missing") {
			names = append(names, skill.Name)
		}
	}
	return suggestions(names, args, prefix)
}

func completeConfigKey(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	if cmd.Name() == "set" && len(args) == 1 && args[0] == "wechat.default_theme" {
		return completeTheme(nil, nil, prefix)
	}
	if cmd.Name() == "set" && len(args) == 1 && (args[0] == "output.pretty" || args[0] == "output.quiet") {
		return suggestions([]string{"true", "false"}, nil, prefix)
	}
	if len(args) != 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return suggestions([]string{"output.pretty", "output.quiet", "wechat.access_token", "wechat.app_id", "wechat.app_secret", "wechat.default_author", "wechat.default_theme"}, nil, prefix)
}

func completeTheme(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	user, _ := config.UserThemesDir()
	project := filepath.Join(config.ProjectConfigDir(), config.ThemesSubDir)
	manager := wechat.NewThemeManager(user, project)
	return suggestions(manager.List(), nil, prefix)
}
