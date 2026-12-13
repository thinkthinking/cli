# @thinkthinking/cli

An interactive terminal workspace and scriptable CLI for WeChat publishing, Codex and DeepSeek Harness. For a standalone binary without Node.js, use the [curl installer](https://github.com/thinkthinking/cli#install-and-update).

```bash
npm install -g @thinkthinking/cli
thinkthinking                             # English keyboard-driven workspace
thinkthinking convert article.md --preview
thinkthinking codex switch openai         # restore a trusted local backup
thinkthinking dsh switch zenmux           # configure ZenMux and sync models
thinkthinking dsh refresh                # refresh an existing ZenMux provider
thinkthinking --json config list          # stable machine-readable output
```

The npm command uses a Node.js launcher. Its platform-specific optional dependency contains the same prebuilt Go binary as the GitHub Release. Keep optional dependencies enabled, and update this installation via npm rather than the standalone installer.

[English guide](https://github.com/thinkthinking/cli#readme) · [简体中文](https://github.com/thinkthinking/cli/blob/master/README.zh-CN.md) · [MIT](https://github.com/thinkthinking/cli/blob/master/LICENSE)
