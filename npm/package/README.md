# @thinkthinking/cli

An interactive terminal workspace and scriptable CLI for WeChat publishing, Codex, Claude Code and DeepSeek Harness. For a standalone binary without Node.js, use the [curl installer](https://github.com/thinkthinking/cli#install-and-update).

```bash
npm install -g @thinkthinking/cli
thinkthinking                             # English keyboard-driven workspace
thinkthinking wechat                      # WeChat publishing workspace
thinkthinking convert article.md --preview
thinkthinking convert - --json < article.md
thinkthinking draft article.md --title "Field notes" --author Alex --cover cover.jpg
thinkthinking codex switch openai         # restore a trusted local backup
thinkthinking codex refresh               # refresh the ZenMux model catalog
thinkthinking claude models               # show the full ZenMux catalog
thinkthinking claude switch zenmux        # configure Claude Code (ZENMUX_API_KEY)
thinkthinking claude refresh              # sync /model for an existing ZenMux setup
thinkthinking dsh switch zenmux           # configure ZenMux and sync models
thinkthinking dsh refresh                 # refresh an existing ZenMux provider
thinkthinking skills                      # select skills and destination (Node.js 22.20+)
thinkthinking --json config list          # stable machine-readable output
```

The npm command uses a Node.js launcher. Its platform-specific optional dependency contains the same prebuilt Go binary as the GitHub Release. Keep optional dependencies enabled, and update this installation via npm rather than the standalone installer.

[English guide](https://github.com/thinkthinking/cli#readme) · [简体中文](https://github.com/thinkthinking/cli/blob/master/README.zh-CN.md) · [MIT](https://github.com/thinkthinking/cli/blob/master/LICENSE)
