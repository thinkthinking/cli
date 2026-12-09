# Terminal workspace

`workspace.go` owns Bubble Tea's input, navigation history, form state, cancellation and result viewport. `pages.go` defines the English workflows and their argument lists. Input is never interpreted by a shell.

`internal/cli/workspace.go` runs the same Cobra commands and services as direct invocation, with an isolated configuration of flags and captured human-readable output. JSON output mode never enters the workspace. `scripts/test_terminal.py` exercises the built executable in a POSIX pseudo-terminal in addition to Go model tests.
