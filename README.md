# thinkthinking

[简体中文](README.zh-CN.md) · **English**

> A local CLI toolbox for agents, scripts, and developers. Install agent skills, publish WeChat drafts, and manage config for Codex, Claude Code and DeepSeek Harness.

[![release](https://img.shields.io/github/v/release/thinkthinking/cli)](https://github.com/thinkthinking/cli/releases)
[![license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

![The thinkthinking terminal workspace: select skills, choose a project or global destination, review sources and follow installation progress](assets/thinkthinking-tui.gif)

Run `thinkthinking` to open the workspace, or `thinkthinking skills` to jump straight to the [skill picker](#install-agent-skills). The preview uses frames rendered by the TUI with example paths and installation results.

**For scripts and agents**, pipe stdout or pass `--json` for a [single JSON result](#json-output) without colors, progress indicators or prompts. The WeChat conversion pipeline is adapted from [wewrite](https://github.com/oaker-io/wewrite).

## Install and update

### Install (macOS / Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/thinkthinking/cli/master/scripts/install.sh | bash
```

The installer downloads and verifies a prebuilt binary from GitHub Releases. It supports x86-64 and ARM64 and installs to `~/.local/bin` by default. No Go, Node.js, or `sudo` is required.

Verify the installation:

```bash
thinkthinking --version
```

If the command is missing or still points to an older version, add this line to `~/.zshrc` or `~/.bashrc` and reopen your terminal:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

### Update

```bash
thinkthinking upgrade --check  # Compare versions without installing
thinkthinking upgrade          # Update the running native binary in place
```

`upgrade` (alias: `update`) supports native macOS and Linux installs, including custom installation paths. It verifies the GitHub Release archive's SHA-256 and checks the new binary's version before atomically replacing the old one. It does not downgrade or change your configuration. For JSON output, use `thinkthinking upgrade --check --json`.

If your installed release does not have the `upgrade` command yet, update once with the shell installer:

```bash
curl -fsSL https://raw.githubusercontent.com/thinkthinking/cli/master/scripts/install.sh | bash -s -- --update
```

The installer replaces the binary without modifying your configuration. It updates `~/.local/bin/thinkthinking` by default and checks the old `/usr/local/bin` location if no binary is installed in the new location. If the old directory is not writable, use the install command above to move to a user-local installation, then follow the `PATH` instructions.

If you installed to a custom directory, pass the same path when updating:

```bash
curl -fsSL https://raw.githubusercontent.com/thinkthinking/cli/master/scripts/install.sh | THINKTHINKING_INSTALL_DIR="$HOME/bin" bash -s -- --update
```

To pin a release, set `THINKTHINKING_VERSION` before `bash` (for example, `THINKTHINKING_VERSION=v0.1.5 bash`).

**Other platforms and existing installs:** On native Windows (x86-64), download the matching `.zip` from [GitHub Releases](https://github.com/thinkthinking/cli/releases). Existing [npm](https://www.npmjs.com/package/@thinkthinking/cli) users should use their original package manager (for npm: `npm install -g @thinkthinking/cli@latest`). The native updaters do not take over package-managed installs.

## Choose your interface

| If you want to… | Run |
|---|---|
| Explore the tools | `thinkthinking` (or `thinkthinking tui`) in a terminal |
| Browse skills without installing | `thinkthinking skills list` |
| Read a result in your terminal | `thinkthinking convert article.md` |
| Save the actual HTML | `thinkthinking convert article.md -o article.html` |
| Parse a result in a script | `thinkthinking --json config list` or `thinkthinking config list \| jq .data` |

**Workspace controls:** ↑/↓ or j/k to move, Enter to select, Esc to go back, q to quit a menu. You can navigate during the opening animation. Small terminals use a compact header. Use `--no-color` or set `NO_COLOR=1` to disable colors in both the workspace and direct commands.

Open **WeChat publishing** (or run `thinkthinking wechat`) for article conversion, HTML preview/export, draft creation, default themes, settings, configuration paths and initialization. **Codex config**, **Claude Code config** and **DeepSeek Harness config** share one menu layout (set up a provider, refresh ZenMux models, browse all models, view status) and show the product mark on terminals of at least 40×20. Draft creation asks for confirmation. Selecting a provider or a model refresh runs the operation immediately. Scroll long results with ↑/↓ and press Enter to return.

**Output contract:** A terminal gets readable text, with errors on stderr. Piped or redirected stdout gets one JSON envelope, including on errors (nonzero exit). `--json` forces JSON even in a pseudo-terminal, `--pretty` requests indented JSON, and `--text` forces text through a pipe. The workspace never opens in JSON mode or without an interactive terminal. Help and shell completions remain plain text.

Agents that allocate a terminal should pass `--json` explicitly.

## Quick start

Convert Markdown locally without WeChat credentials:

```bash
thinkthinking convert article.md --output article.html
```

To create a draft, first set up your [WeChat credentials](#wechat-credentials):

```bash
thinkthinking init
thinkthinking config set wechat.app_id wx_your_appid
thinkthinking config set wechat.app_secret your_appsecret

thinkthinking draft article.md \
  --title "Article title" --author "Your name" --cover cover.jpg
```

## Command reference

| Command | Description |
|---|---|
| `thinkthinking tui` | Open the keyboard-driven workspace |
| `thinkthinking -v` / `thinkthinking --version` | Show version information |
| `thinkthinking init [--local] [--force]` | Create user or project configuration |
| `thinkthinking config path` | Show configuration paths and load status |
| `thinkthinking config get <key>` | Read a configuration value |
| `thinkthinking config set <key> <value>` | Write a configuration value |
| `thinkthinking config list` | List configuration with sensitive values redacted |
| `thinkthinking wechat` | Open the WeChat publishing workspace |
| `thinkthinking convert <file>` | Convert Markdown to WeChat-compatible HTML; use `-` for stdin |
| `thinkthinking draft <file>` | Create a WeChat Official Account draft |
| `thinkthinking codex` | Choose an operation and provider interactively |
| `thinkthinking codex switch zenmux\|openai` | Switch Codex provider configuration without logging in |
| `thinkthinking codex refresh` | Refresh the ZenMux catalog without switching providers |
| `thinkthinking codex models` | Browse the live ZenMux models Codex can use without writing files |
| `thinkthinking codex status` | Inspect the root provider, catalog, and auth file presence |
| `thinkthinking claude` | Open the Claude Code workspace |
| `thinkthinking claude models` | Browse the full live ZenMux Anthropic catalog without writing files |
| `thinkthinking claude switch zenmux` | Set up ZenMux and populate `/model` |
| `thinkthinking claude refresh` | Sync `/model` without changing connection settings |
| `thinkthinking claude status` | Inspect the local gateway and picker count |
| `thinkthinking dsh` | Open the DeepSeek Harness workspace |
| `thinkthinking dsh switch zenmux` | Configure ZenMux and sync models without changing the default model |
| `thinkthinking dsh refresh` | Refresh only the existing ZenMux model list |
| `thinkthinking dsh models` | Browse the live ZenMux models for DeepSeek Harness without writing files |
| `thinkthinking dsh status [--patch-file <file>]` | Inspect the local ZenMux route and model list |
| `thinkthinking skills` | Select skills, review sources and choose where to install |
| `thinkthinking skills list` | Read the current catalog without installing |
| `thinkthinking skills install --scope project\|global <name...>` | Install named entries; use `--all` instead of names for the entire catalog |
| `thinkthinking skills installed [--scope project\|global]` | Inspect installed skills and Claude Code links (both scopes by default) |
| `thinkthinking skills update --scope project\|global <name...>` | Refresh named skills from their recorded sources; add `--dry-run` to preview |
| `thinkthinking skills remove --scope project\|global <name...>` | Preview removal; pass `--yes` to apply |
| `thinkthinking doctor` | Diagnose the local installation, PATH, configuration and dependencies |
| `thinkthinking completion <shell>` | Generate Bash, Zsh, Fish, or PowerShell completions |
| `thinkthinking upgrade [--check]` | Update the native CLI, or only check for an update (alias: `update`) |
| `thinkthinking uninstall [--yes]` | Preview native removal; pass `--yes` to remove only this binary |

Global flags: `--json`, `--text`, `--config`, `--pretty`, `--quiet`, `--no-color`, `--trace-id`, `--verbose`. Run any command with `-h` for usage and examples.

### Diagnostics, completion, and uninstall

`thinkthinking doctor` is local and read-only. It reports the running binary, PATH alternatives, the Node/npm/npx/Git requirements for skills, and local config availability, without showing credentials or testing remote services. `codex status` reports the root config (not profile overrides or a running session); `claude status` checks user settings and the shell; `dsh status` reads the selected patch. They report credential or auth-file **presence** only.

For Zsh, run `thinkthinking completion zsh --help` for setup instructions (substitute `bash`, `fish`, or `powershell` as needed). Completion includes skill names, scopes, providers, config keys, themes and common file flags. Tab completion doesn't fetch the skills catalog; it uses the bundled snapshot or an explicitly selected local catalog file.

Run `thinkthinking uninstall` to see the executable path, then `thinkthinking uninstall --yes` to remove it on macOS or Linux. It does not remove configuration, skills, or shell settings. For npm installs use `npm uninstall -g @thinkthinking/cli` (or the equivalent in the package manager used for installation). For a downloaded Windows binary, close it and remove the executable manually.

### Install agent skills

Open **Install skills** or run `thinkthinking skills`. All entries start selected (● selected, ○ unselected). Use **Space** to toggle one, **a** to select or clear all, **r** to reload, and **Enter** to continue. Choose the current project (`$PWD/.agents/skills`) or your account (`~/.agents/skills`). Review both installation paths, sources and skill count. Press Tab to inspect bundle contents, then Enter to install. Esc goes back or cancels a running install; completed installations remain.

```bash
thinkthinking skills list
thinkthinking skills install --scope project vibe-writing frontend-design
thinkthinking skills install --scope global zenmux-context
thinkthinking skills install --scope project void cloudflare
thinkthinking skills install --scope project vercel-react-best-practices web-design-guidelines
```

The picker groups entries under **thinkthinking**, **zenmux**, **Cloudflare**, **Vercel**, and **UI Design**. An entry marked `bundle` can install several skills. The review shows the expanded count. Individually listed skills take priority and are never added back through a bundle if deselected.

Installing skills requires Node.js ≥22.20, npm/npx and Git. Browsing the catalog does not. Both the picker and direct installs use `npx skills@1.10.1 add` with `--agent universal claude-code`. Each skill lives in `.agents/skills/<name>` and Claude Code links to it from `.claude/skills/<name>` (a directory junction on Windows). Global installs use your home directory; `CLAUDE_CONFIG_DIR` overrides the global `.claude` directory.

Direct installs skip the review. Only install trusted sources: existing universal skills may be replaced. The CLI skips and reports conflicting Claude Code entries rather than overwriting them. A missing link or fallback copy is reported as an incomplete install.

Projects that require pnpm or another package manager need no `package.json` changes. The CLI gives `npx` a temporary `--prefix` while keeping the current working directory for project installs. To use a custom registry for the installer, set `npm_config_registry` or use your user-level npm configuration, not the project's `.npmrc`.

**Edit the catalog without releasing the CLI:** update [catalog.json](internal/core/skills/catalog.json) on `master`. Each visit reads the GitHub raw file. If GitHub is unavailable, the interface identifies the embedded snapshot. For local testing, set `THINKTHINKING_SKILLS_CATALOG` to a JSON file or an HTTPS URL. Entries have a unique `name` and a `source` (GitHub `owner/repo` or HTTPS URL). Use `"bundle": true` for sites exposing `/.well-known/agent-skills/index.json`.

### Maintain installed skills

```bash
thinkthinking skills installed                       # Show project and global installs
thinkthinking skills update --scope project cloudflare --dry-run
thinkthinking skills update --scope project cloudflare
thinkthinking skills remove --scope project cloudflare        # Preview
thinkthinking skills remove --scope project cloudflare --yes  # Apply
```

Update and removal take explicit skill names and scope. `update` reinstalls from the HTTPS source and ref recorded in the skills lock, not from the current catalog. Both commands refuse untracked skills and independent Claude Code copies or conflicting links. They also refuse locally edited or unverifiable project skills. The global lock cannot verify local edits, so back up any customizations before refreshing or removing a global skill. Removal only touches the named universal folders, matching Claude Code links and lock entries; it does not traverse other agent directories.

### Codex config

```bash
thinkthinking codex
thinkthinking codex switch zenmux
thinkthinking codex refresh
thinkthinking codex switch openai
thinkthinking codex switch openai --auth-file /private/path/openai.json
```

- Codex Desktop and CLI are supported. Switching and refreshing require an existing `~/.codex/config.toml` (or `config.toml` under `CODEX_HOME`). If missing, install and launch Codex or check the directory. Close Codex before switching providers and restart it afterward.
- ZenMux setup requires network access. Desktop-only installs use ZenMux model IDs after filtering for text, Responses and tool support. If a local Codex CLI is available, `codex debug models` also matches built-in models and tests the new catalog before replacing the existing one. Set `CODEX_BIN` to override the executable. Set `ZENMUX_API_KEY` in the environment that launches Codex; `thinkthinking` does not read `.env` files, save the key, or log in. See the [ZenMux Codex guide](https://docs.zenmux.ai/zh/best-practices/codex).
- The default ZenMux switch preserves unrelated settings. `--full-access-preset` explicitly sets `approval_policy="never"` and `sandbox_mode="danger-full-access"`; switching back to OpenAI does **not** undo those settings.
- Switching back to OpenAI restores a valid, nonempty JSON object from `CODEX_HOME/auth.json.bck` or `--auth-file` and removes only the ZenMux selectors. Prepare your own trusted backup and never share or commit authentication files.
- The catalog is written to `CODEX_HOME/model-catalogs/zenmux.json` with a `.source.json` snapshot. `thinkthinking codex refresh --output <file>` writes to a different path without changing Codex's config reference. Changed account files receive private `.bak.*` backups.

### Claude Code config

```bash
thinkthinking claude models             # public catalog, no key required
thinkthinking claude refresh            # already using ZenMux in settings or your shell
thinkthinking claude switch zenmux      # otherwise, configure the gateway and picker
thinkthinking claude status
```

- Restart Claude Code **2.1.242+** and open `/model`. [Gateway discovery](https://code.claude.com/docs/en/llm-gateway-protocol#model-discovery) filters IDs by name, so the CLI writes every [ZenMux Anthropic model](https://zenmux.ai/api/anthropic/v1/models) to [`modelPicker.options`](https://code.claude.com/docs/en/settings-reference#modelpicker) with its original ID. The default model and `availableModels` stay unchanged. Permissions and managed settings can still limit selection.
- If you followed the [ZenMux shell setup](https://zenmux.ai/docs/best-practices/claude-code.html), use **refresh**. It only updates the picker. Otherwise, **switch zenmux** sets `ANTHROPIC_BASE_URL` and uses [`apiKeyHelper`](https://code.claude.com/docs/en/settings-reference#apikeyhelper) to read `ZENMUX_API_KEY` at runtime for new setups. It masks shell `ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN` in the settings file, not the shell. It does not copy the key or replace a different helper. It also sets `CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS=1`, `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`, and `CLAUDE_CODE_ATTRIBUTION_HEADER=0` in `env` unless already specified.
- The target is `~/.claude/settings.json` or `$CLAUDE_CONFIG_DIR/settings.json`. Use `--settings-file <path>` for a separate file, then `claude --settings <path>`; project settings cannot supply the picker. Changed existing files get a private `.bak.*` backup. The picker hides built-in options by default, keeps manual entries and replaces entries whose description is `ZenMux · <model ID>`. `status` counts all picker options, including custom ones. `claude-code` is an alias for `claude`.

### DeepSeek Harness config

```bash
thinkthinking dsh switch zenmux
thinkthinking dsh refresh
thinkthinking dsh refresh --patch-file ./cordis.patch.yml
```

- `switch zenmux` sets up the `llm-pi-ai` ZenMux provider using Anthropic Messages at `https://zenmux.ai/api/anthropic`. Only the `ZENMUX_API_KEY` reference is saved. The public catalog needs no key; make the key available to DeepSeek Harness when using the models.
- `refresh` replaces only the provider's `models` list, including manual model edits. It keeps the [ZenMux API](https://zenmux.ai/api/anthropic/v1/models) order, names, token limits and supported `text` / `image` inputs. Missing limits use Harness defaults. Every model gets `off: null`, `low: low`, `medium: medium` and `high: high`.
- Both commands target `~/.dsh/profiles/desktop/cordis.patch.yml` unless you pass `--patch-file`. Changed files receive a private `.bak.*` backup before replacement. Neither command changes the default model or other providers.

### Convert Markdown for WeChat

```bash
thinkthinking convert article.md
thinkthinking convert article.md --output dist/article.html
thinkthinking convert article.md --theme midnight
thinkthinking convert - < article.md
```

Built-in themes: `default`, `minimal`, `midnight`, `newspaper`, and `tech-modern`. Override a theme with a YAML file of the same name in `~/.thinkthinking/themes/` or `./.thinkthinking/themes/`. Disable individual compatibility tweaks with `--no-darkmode`, `--no-footnotes`, or `--no-containers`.

To paste formatted content into WeChat's editor, use rich HTML rather than copying raw HTML source:

| Method | Command | When to use it |
|---|---|---|
| Rich-text clipboard (macOS) | `thinkthinking convert article.md --copy` | Paste into the editor with Cmd+V |
| Browser preview | `thinkthinking convert article.md --preview` | Review the layout, then use the preview page's copy button |
| Draft API | `thinkthinking draft article.md --title … --author … --cover …` | Send content to the draft box without using the clipboard |

`--copy`, `--preview`, and `--output` can be combined. Successful clipboard operations return `copied: true`; browser previews return `preview_path` and `opened`.

### Create a WeChat draft

```bash
thinkthinking draft article.md \
  --title "Article title" --author "Your name" --cover cover.jpg

thinkthinking draft article.html \
  --title "Article title" --author "Your name" --cover cover.jpg
```

The file extension determines how the body is handled: `.md` and `.markdown` are converted; `.html` and `.htm` are used directly. `--title`, `--author`, and `--cover` are required. Local body images are uploaded and rewritten to their WeChat URLs; remote HTTP(S) images are left alone. Use `--no-upload-images` to disable body image uploads, `--theme` to select a Markdown theme, or `--digest` to supply your own summary. The command creates a draft, not a public post.

## WeChat credentials

On the [WeChat Official Accounts Platform](https://mp.weixin.qq.com/), obtain your AppID and AppSecret, allowlist the public outbound IP of the machine running the CLI, and verify that your account has access to the media and draft APIs. Save the AppSecret securely when it is shown.

Use `thinkthinking config set` as shown in the [quick start](#quick-start), edit `~/.thinkthinking/config.yaml`, or set `WECHAT_APP_ID` and `WECHAT_APP_SECRET` in your environment. Run `thinkthinking config path` to see which configuration is loaded and `thinkthinking config list` to check values with credentials redacted.

## Configuration

Configuration is loaded from `~/.thinkthinking/config.yaml` (user) and `./.thinkthinking/config.yaml` (project). Use `thinkthinking init --local` to create the project file. Precedence, highest first: CLI flags, environment variables, project configuration, user configuration, then defaults.

| Environment variable | YAML key |
|---|---|
| `WECHAT_APP_ID` | `wechat.app_id` |
| `WECHAT_APP_SECRET` | `wechat.app_secret` |
| `WECHAT_ACCESS_TOKEN` | `wechat.access_token` |
| `WECHAT_AUTHOR` | `wechat.default_author` |
| `WECHAT_THEME` | `wechat.default_theme` |

## JSON output

When stdout is redirected or you request `--json` / `--pretty`, each command result is one envelope on stdout. Diagnostics use stderr. The same service drives text and JSON: only their presentation differs.

```json
{ "ok": true, "data": {}, "error": null }
```

```json
{ "ok": false, "data": null, "error": { "code": "WECHAT_AUTH_ERROR", "message": "...", "details": {} } }
```

## Development

Requires Go. The CLI entry point is `cmd/thinkthinking`; conversion, publishing, and provider management services live under `internal/core`.

```bash
make build     # build bin/thinkthinking
make test      # run tests
make lint      # check formatting and run go vet
make fmt       # format Go code
make snapshot  # build cross-platform release artifacts locally
```

## Releasing

Pushing to `master` automatically runs the GitHub Actions `release` workflow. The workflow derives the next version from Conventional Commits since the last tag (breaking → major, `feat` → minor, otherwise patch), bumps `npm/package/package.json`, prepends entries to `CHANGELOG.md`, commits, and creates a matching `vX.Y.Z` tag. GoReleaser and the npm publish then run in the same workflow run. Pushes containing only non-user-facing commits (such as `docs`, `chore`, `ci`, `test`, `build` or `style`) skip the release.

You can also run the workflow manually on `master` and choose `patch`, `minor` or `major`, or enter an explicit version in the `version` input (or raise `npm/package/package.json` yourself); the tag always matches the version. Pushing a `vX.Y.Z` tag manually still triggers the build and publish jobs.

## Roadmap

- [x] Bubble Tea terminal workspace for people, direct commands and JSON for automation
- [ ] Local API / GUI and MCP server
- [ ] WeChat image-post drafts

## License

[MIT](LICENSE)
