# Changelog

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
