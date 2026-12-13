package tui

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/thinkthinking/cli/internal/core/output"
)

func menu(title, note string, items ...item) page {
	return page{title: title, note: note, items: items}
}
func goTo(label, hint, section string) item {
	return item{label, hint, func(m *model) tea.Cmd { return m.push(m.section(section)) }}
}
func run(label, hint string, args ...string) item {
	return item{label, hint, func(m *model) tea.Cmd { return m.begin(args) }}
}
func back(label string) item {
	return item{label, "No changes will be made.", func(m *model) tea.Cmd { return m.back() }}
}
func form(title, note string, fields []field, submit func(*model, []string) tea.Cmd) page {
	return page{title: title, note: note, fields: fields, values: make([]string, len(fields)), submit: submit}
}
func (m *model) previewChanges(title, note, applyHint string, args ...string) page {
	preview := slices.Clone(args)
	if !m.dry {
		preview = append(preview, "--dry-run")
	}
	items := []item{run("Preview changes", "Validate without replacing live files.", preview...)}
	if !m.dry {
		items = append(items, run("Apply changes", applyHint, args...))
	}
	return menu(title, note, items...)
}
func (m *model) section(id string) page {
	switch id {
	case "home":
		return menu("Start here", "Choose a tool. You can also run each workflow directly from your shell.",
			goTo("WeChat publishing", "Convert articles and create drafts.", "wechat"),
			goTo("Codex providers", "Switch provider or refresh the model catalog.", "codex"),
			goTo("DeepSeek Harness", "Configure ZenMux or refresh its model list.", "dsh"),
			goTo("Configuration", "Inspect settings and manage local preferences.", "settings"),
			run("Build information", "Show the version and commit of this binary.", "--version"),
		)
	case "wechat":
		return menu("WeChat publishing", "Work locally to convert, or send a draft to your Official Account.",
			goTo("Convert Markdown", "No WeChat credentials required.", "convert"),
			goTo("Create a draft", "Uploads local images and cover; never publishes publicly.", "draft"),
		)
	case "convert":
		return form("Convert Markdown", "Enter a file path without shell quotes.", []field{{"Markdown file", "article.md"}}, func(m *model, v []string) tea.Cmd {
			path := v[0]
			items := []item{
				run("Show article summary", "Local conversion with no file writes.", "convert", "--", path),
				run("Open browser preview", "View the formatted article and copy rich HTML.", "convert", "--preview", "--", path),
			}
			if runtime.GOOS == "darwin" {
				items = append(items, run("Copy rich HTML", "Copy directly into the WeChat editor.", "convert", "--copy", "--", path))
			}
			items = append(items, item{"Save HTML to file", "Choose the destination before writing.", func(m *model) tea.Cmd {
				return m.push(form("Save HTML", "An existing destination file will be replaced.", []field{{"Output file", "article.html"}}, func(m *model, v []string) tea.Cmd {
					return m.push(menu("Save HTML?", output.Printable(v[0]), back("Back to editing"), run("Write file", "Create or replace the destination.", "convert", "-o", v[0], "--", path)))
				}))
			}})
			return m.push(menu("Convert Markdown", output.Printable(path), items...))
		})
	case "draft":
		return form("Create a draft", "WeChat credentials must already be configured.", []field{{"Article file", "article.md or article.html"}, {"Title", "Field notes"}, {"Author", "Author name"}, {"Cover image", "cover.jpg"}}, func(m *model, v []string) tea.Cmd {
			return m.push(menu("Create this draft?", fmt.Sprintf("%s · by %s\nArticle: %s\nCover: %s", output.Printable(v[1]), output.Printable(v[2]), output.Printable(v[0]), output.Printable(v[3])), back("Back to editing"), run("Create WeChat draft", "Uploads assets and creates a draft on your account.", "draft", "--title="+v[1], "--author="+v[2], "--cover="+v[3], "--", v[0])))
		})
	case "codex":
		return menu("Codex providers", "Close Codex before switching providers and restart it afterward.",
			goTo("Switch provider", "Preview or apply a provider switch.", "switch"),
			goTo("Refresh model catalog", "Validate the ZenMux catalog without switching accounts.", "refresh"),
		)
	case "switch":
		return menu("Switch provider", "Select the provider you want to use.",
			goTo("OpenAI", "Restore your trusted local authentication backup.", "openai"),
			goTo("ZenMux", "Refresh the catalog and set the Responses provider.", "zenmux"),
		)
	case "openai", "zenmux", "refresh":
		args := []string{"codex", "switch", id}
		title := "Switch to OpenAI"
		if id == "zenmux" {
			title = "Switch to ZenMux"
		}
		if id == "refresh" {
			title = "Refresh ZenMux catalog"
			args = []string{"codex", "refresh", "zenmux"}
		}
		note := "Preview first. Apply changes only when you are ready."
		if slices.Contains(m.extra, "--full-access-preset") {
			note = "Warning: applying disables sandbox and approvals. Switching back does not undo this."
		}
		return m.previewChanges(title, note, "Write changes to the local Codex installation.", args...)
	case "dsh":
		return menu("DeepSeek Harness", "Manage ZenMux without changing your default model.",
			goTo("Configure ZenMux", "Set up Anthropic Messages and refresh the model list.", "dsh-switch"),
			goTo("Refresh ZenMux models", "Keep existing provider settings.", "dsh-refresh"),
		)
	case "dsh-switch":
		return m.previewChanges("Configure ZenMux", "DeepSeek Harness will use ZENMUX_API_KEY at runtime.",
			"Update the provider and its models in the profile patch.", "dsh", "switch", "zenmux")
	case "dsh-refresh":
		return m.previewChanges("Refresh ZenMux models", "Only the model list in the DeepSeek Harness profile will be replaced.",
			"Replace the existing list, including manual model edits.", "dsh", "refresh", "zenmux")
	case "settings":
		return menu("Configuration", "Inspect effective settings. Credentials are redacted in the list.",
			run("View settings", "Show merged settings, with secrets masked.", "config", "list"),
			run("Configuration paths", "Find your configuration file and see what was loaded.", "config", "path"),
			run("Initialize configuration", "Create a user config only if it does not exist.", "init"),
			goTo("Set default theme", "Set the theme for future Markdown conversions.", "theme"),
		)
	case "theme":
		var items []item
		for _, theme := range strings.Fields("default minimal midnight newspaper tech-modern") {
			items = append(items, run(theme, "Save this theme to user preferences.", "config", "set", "wechat.default_theme", theme))
		}
		return menu("Default theme", "Choose a built-in theme to save to your user configuration.", items...)
	default:
		panic("unknown workspace section: " + id)
	}
}
