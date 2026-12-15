# Repository Guidelines

> **Maintenance rule:** `AGENTS.md` is the single source of truth for repository guidance. Update only this file. `CLAUDE.md` is a symlink to `AGENTS.md`, so Claude Code receives the same instructions automatically. Do not replace `CLAUDE.md` with a separate copy.

## Project Structure & Module Organization

`thinkthinking` is a Go 1.25 module (`github.com/thinkthinking/cli`).

- `cmd/thinkthinking/main.go`: process entry point.
- `internal/cli/`: Cobra commands, flags, and presentation.
- `internal/app/container.go`: dependency container shared by the CLI and TUI.
- `internal/core/<domain>/`: reusable provider, publishing, output, skills, upgrade, and installation services. Keep embedded templates and themes beside their package.
- `internal/tui/`: Bubble Tea workspace.
- `internal/config/`: layered configuration loading and environment overrides.
- `scripts/`: installer, terminal smoke test, and release preparation.
- `npm/package/`: npm wrapper; `npm/scripts/build-packages.mjs` builds platform subpackages from GitHub Release assets.
- `assets/` and `examples/`: demo media and sample content.

### Architecture and Data Flow

`cmd/thinkthinking` delegates to `internal/cli`. The CLI uses Cobra; `PersistentPreRun` builds an `app.Container` and stores it in the command context. Keep `internal/cli` limited to wiring and presentation; reusable behavior belongs in `internal/core/*`.

- `internal/app/container.go` assembles configuration, logging, provider services, the WeChat converter/draft service, clipboard, preview, and the output writer. New transports such as the TUI or a future server should reuse core services through this container rather than duplicating logic.
- `internal/core/output` defines the shared output contract. Commands receive an `OutputWriter` selected in `internal/cli/root.go`: a JSON envelope (`{"ok","data","error"}`) for `--json`/`--pretty` or non-terminal stdout, human-readable text for terminals, and `--text` to force text while piping. JSON always goes to stdout; diagnostics, progress, and errors go to stderr. Return structured errors with stable codes from `internal/core/output/error.go` and `*output.AppError`. Text views reuse JSON tags through marshaling, so service result structs need accurate `json` tags.
- The root command's no-argument interactive path launches the Bubble Tea workspace in `internal/tui`. The TUI executes the same Cobra commands through the runner in `internal/cli/workspace.go` with `--text` and captured output. Pass user input as arguments, never through a shell. Settings for a function belong in that function's menu, not the home page.

### Configuration and Guarded File Writes

- `internal/config` loads `defaults → user (~/.thinkthinking/config.yaml) → project (./.thinkthinking/config.yaml) → whitelisted environment variables`. An explicit `--config` replaces the default search path. See `loader.go` for the environment whitelist; `config list` redacts sensitive keys.
- Provider services (`internal/core/codex`, `internal/core/claude`, `internal/core/dsh`) edit user-managed Codex config/auth, Claude settings, and DSH profile patches. Share `internal/core/configfile`: resolve symlinks with `ManagedPath`, inspect/read safely, lock using the `*.lock` mkdir protocol, back up, re-check bytes, and commit atomically through `Commit`. Preserve this pattern for writes to external configuration files.
- `internal/core/zenmux` provides shared ZenMux catalog fetching and parsing; provider services inject download functions for deterministic tests.
- `internal/core/skills` validates a declarative catalog (embedded `catalog.json` plus remote/local override), plans installs, and delegates installation to `npx skills@1.10.1`. Catalog entries are data, never commands. Project and global installs link the universal and Claude Code directories; verify links after installation.
- `internal/core/wechat` implements Markdown-to-WeChat HTML conversion using goldmark, embedded themes with user/project overrides, media upload, and draft creation. `internal/core/preview` and `internal/core/clipboard` handle output delivery.
- `internal/core/upgrade` and `internal/core/installation` handle native self-upgrade and uninstall. They refuse to overwrite package-managed installations (npm, Homebrew, system paths). `scripts/install.sh` is the standalone installer; `npm/package` is a wrapper whose platform subpackages are built by `npm/scripts/build-packages.mjs` from GitHub Release assets.

## Build, Test, and Development Commands

```bash
make build                              # Build bin/thinkthinking with version metadata via ldflags
make run ARGS="--version --pretty"      # Run from source
make fmt                                # Run gofmt -w .
make lint                               # Check gofmt -l . and run go vet ./...
make test                               # go test ./... && bash scripts/test_install.sh
make snapshot                           # Build cross-platform artifacts with GoReleaser, no publish

go test ./...                           # All unit tests
go test -race ./...                     # CI race-enabled unit suite
go test ./internal/core/claude -run TestSwitchAndRefresh  # Run one test
make build && python3 scripts/test_terminal.py bin/thinkthinking  # PTY workspace smoke tests
bash scripts/test_install.sh            # Installer fixture tests
BUMP=patch node scripts/prepare-release.mjs --dry-run  # Preview next version/changelog (BUMP=patch|minor|major, VERSION=x.y.z)
```

CI (`.github/workflows/test.yml`) runs the `gofmt` check, `go vet`, `go test -race ./...`, the terminal PTY test, the installer test, and a release-preparation dry run.

## Coding Style & Naming Conventions

Use `gofmt` tabs and idiomatic Go naming: lowercase package names, `CamelCase` for exported identifiers, and `camelCase` for internal identifiers. Name tests `*_test.go` and `TestBehavior`. Keep CLI orchestration in `internal/cli` and reusable behavior in `internal/core`.

## Testing Guidelines

Use Go's standard `testing` package with tests beside their package. Prefer table-driven cases, `t.TempDir()`, and `t.Setenv()`; inject network/download functions in provider, WeChat, and upgrade tests instead of calling live services. There is no numeric coverage threshold. Before submitting, run `make lint`, `go test -race ./...`, installer tests, and PTY smoke tests for CLI behavior changes.

## Release Process

Releases are driven by `.github/workflows/release.yml` on pushes to `master` (automatic bump from Conventional Commits: breaking → major, `feat` → minor, otherwise patch; pushes with no user-facing changelog entries are skipped), via `workflow_dispatch` (bump: patch/minor/major, optional explicit version), or on a tag push. `scripts/prepare-release.mjs` computes the next version from the latest `v*` tag and `npm/package/package.json`, updates `package.json` and `optionalDependencies`, and generates `CHANGELOG.md` entries from Conventional Commits since the last tag. A manually raised version in `npm/package/package.json` is preserved. The workflow commits and tags `vX.Y.Z`, then runs GoReleaser and npm publish.

## Commit & Pull Request Guidelines

Follow Conventional Commits from history, e.g. `feat(claude): ...`, `fix(skills): ...`, or `feat(cli)!: ...` for breaking changes. Changelog generation filters `chore`, `docs`, `test`, `ci`, `build`, and `style` commits. Keep pull requests focused and include a behavior summary, linked issue when available, verification commands/results, and terminal captures or screenshots for visible TUI/CLI changes. When asked to commit code, push the resulting commit(s) to the remote by default unless told otherwise.

## Security & Configuration Tips

Never commit credentials. Redact secret values; keep JSON output on stdout and diagnostics/errors on stderr. Edit external provider configuration only through `internal/core/configfile` to preserve symlink checks, locking, backups, and atomic commits. Treat skill catalog entries as data, never executable commands, and never overwrite package-managed installs.
