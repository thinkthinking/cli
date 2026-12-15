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

// A menu with a product mark in its header.
func client(logo, title, note string, items ...item) page {
	p := menu(title, note, items...)
	p.logo = logo
	return p
}

// Codex, Claude Code and DeepSeek Harness share one menu shape and naming.
func clientItems(name string, first item, refreshHint string) []item {
	return []item{first,
		run("Refresh ZenMux models", refreshHint, name, "refresh"),
		run("Browse all models", "Fetch the live ZenMux list without writing files.", name, "models"),
		run("View status", "Inspect the local configuration without a network request.", name, "status"),
	}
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

// Keep settings with their workflow. The direct `config` shortcut reuses them.
func wechatSettings() []item {
	return []item{
		goTo("Set default theme", "Set the theme for future Markdown conversions.", "theme"),
		run("View settings", "Show merged settings, with secrets masked.", "config", "list"),
		run("Configuration paths", "Find your configuration file and see what was loaded.", "config", "path"),
		run("Initialize configuration", "Create a user config only if it does not exist.", "init"),
	}
}

func (m *model) section(id string) page {
	switch id {
	case "home":
		return menu("Start here", "Choose a tool, or run its command directly in your shell.",
			goTo("WeChat publishing", "Convert articles, create drafts and customize WeChat settings.", "wechat"),
			goTo("Codex config", "Switch provider, refresh ZenMux models or view status.", "codex"),
			goTo("Claude Code config", "Configure ZenMux, refresh /model or view status.", "claude"),
			goTo("DeepSeek Harness config", "Configure ZenMux, refresh its models or view status.", "dsh"),
			goTo("Install skills", "Choose skills from the catalog and install globally or in this project.", "skills"),
			run("Build information", "Show the version and commit of this binary.", "--version"),
		)
	case "skills":
		return page{title: "Install skills", picker: &skillPicker{}}
	case "wechat":
		items := []item{
			goTo("Convert Markdown", "No WeChat credentials required.", "convert"),
			goTo("Create a draft", "Uploads local images and cover; never publishes publicly.", "draft"),
		}
		return client("wechat", "WeChat publishing", "Convert articles, create drafts or manage publishing settings.", append(items, wechatSettings()...)...)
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
		return client("codex", "Codex config", "Close Codex before switching providers and restart it afterward.",
			clientItems("codex", goTo("Switch provider", "Choose OpenAI or ZenMux.", "switch"),
				"Update the ZenMux catalog without switching accounts.")...)
	case "switch":
		note := "Press Enter to switch providers immediately."
		if slices.Contains(m.extra, "--full-access-preset") {
			note = "Warning: switching to ZenMux disables sandbox and approvals. Switching back does not undo this."
		}
		return client("codex", "Switch provider", note,
			run("OpenAI", "Restore your trusted local authentication backup.", "codex", "switch", "openai"),
			run("ZenMux", "Refresh the catalog and set the Responses provider.", "codex", "switch", "zenmux"),
		)
	case "claude":
		return client("claude", "Claude Code config", "Use /model in Claude Code 2.1.242+. Already using ZenMux? Choose Refresh.",
			clientItems("claude", run("Configure ZenMux", "Set the gateway, use ZENMUX_API_KEY and sync the picker.", "claude", "switch", "zenmux"),
				"Update /model without changing credentials or the default.")...)
	case "claude-switch":
		return client("claude", "Claude Code config", "Choose the provider to configure.",
			run("ZenMux", "Set the gateway, use ZENMUX_API_KEY and sync the picker.", "claude", "switch", "zenmux"))
	case "dsh":
		return client("dsh", "DeepSeek Harness config", "Manage ZenMux without changing your default model.",
			clientItems("dsh", run("Configure ZenMux", "Set up Anthropic Messages and refresh the model list.", "dsh", "switch", "zenmux"),
				"Replace the model list and keep provider settings.")...)
	case "dsh-switch":
		return client("dsh", "DeepSeek Harness config", "Choose the provider to configure.",
			run("ZenMux", "Set up Anthropic Messages and refresh the model list.", "dsh", "switch", "zenmux"))
	case "settings":
		return client("wechat", "WeChat settings", "Inspect effective settings. Credentials are redacted in the list.", wechatSettings()...)
	case "theme":
		var items []item
		for _, theme := range strings.Fields("default minimal midnight newspaper tech-modern") {
			items = append(items, run(theme, "Save this theme to user preferences.", "config", "set", "wechat.default_theme", theme))
		}
		return client("wechat", "Default theme", "Choose a built-in theme to save to your user configuration.", items...)
	default:
		panic("unknown workspace section: " + id)
	}
}
