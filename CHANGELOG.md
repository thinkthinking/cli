# Changelog

## 0.9.0 · 2026-12-16

- **cli:** Add update alias for self-upgrade command
- **claude:** Disable experimental betas, nonessential traffic, and attribution header by default

## 0.8.1 · 2026-12-15

- No user-facing changes.

## 0.8.0 · 2026-12-15

- **cli:** Add model browsing and unify provider config menus

## 0.7.0 · 2026-12-15

- Add Claude Code to the workspace and CLI: browse the ZenMux Anthropic catalog, configure the gateway, refresh `/model`, and inspect local status without changing the default model.

## 0.6.0 · 2026-12-14

- Add Cloudflare (`void`, `cloudflare`) and Vercel (`vercel-react-best-practices`, `web-design-guidelines`) groups to the skills catalog.
- Add `thinkthinking upgrade` for macOS and Linux native installs, with a read-only `--check` mode and checksum-verified replacement.
- Add `skills installed`, `skills update`, and confirmation-gated `skills remove`, with project/global scopes and protection for locally edited project skills.
- Add read-only `doctor`, `codex status`, and `dsh status`, argument completion, and preview-first native `uninstall`.

## 0.5.0 · 2026-12-14

- Project and global skill installs now use the native `skills` installer to link Claude Code to `.agents/skills`. The review and install report show both paths (`path` and `claude_path` in JSON).
- Preserve conflicting Claude Code skills and report incomplete installs when a link is missing or the installer falls back to a copy.

## 0.4.1 · 2026-12-13

- Fix `EBADDEVENGINES` when installing skills from projects that require pnpm or another package manager. The installer runs with a temporary npm prefix and keeps the selected destination.

## 0.4.0 · 2026-12-13

- Codex switch and refresh now require an existing `config.toml` and work with Desktop alone. The CLI is optional for catalog matching and validation.
- Find publishing settings under WeChat instead of a separate home menu. The workspace features an animated `thinkthinking` wordmark, selection dots, and contextual status cues.
- Direct terminal commands highlight results, warnings and errors while keeping JSON output free of colors and progress messages.
- Select skills from a live GitHub catalog, inspect bundles, and install into a project or globally with `skills`.
- **Breaking:** Use `convert <file>` / `convert -`, `draft <file>`, and `codex` / `dsh` with `switch <provider>` or `refresh`. Removed compatibility commands, aliases and legacy input flags.

## 0.3.0 · 2026-12-13

- Configure ZenMux for DeepSeek Harness with `dsh switch zenmux` or refresh its model list with `dsh refresh`.
- Selecting a provider or model refresh in the workspace now applies the change immediately. Validation and backups still run automatically.
- **Migration:** Codex and DeepSeek Harness no longer accept `--dry-run` or emit `dry_run`. Commands using the removed flag fail without writing files. Markdown browser previews are unchanged.

## 0.2.0 · 2026-12-09

- Launch `thinkthinking` in a terminal for the English Bubble Tea workspace. Navigate with the arrow keys, complete article forms, review changes, and scroll results.
- Direct commands show readable text in a terminal. Pipe stdout or use `--json` to keep the previous envelope; `--pretty` still means indented JSON. Use `--text` to pipe a readable report.
- Use `convert`, `draft`, `codex switch` and `codex refresh` for common workflows. The previous command names remain available. `convert -` reads stdin.
- The standalone installer verifies SHA-256 checksums, tests the new binary before replacing the old one, and supports `--update`. New installs default to `~/.local/bin`; npm remains supported.

**Migration:** Scripts capturing stdout need no changes. If an agent uses a pseudo-terminal and parses output, pass `--json` explicitly. The workspace itself is for human use; use direct commands for automation.
