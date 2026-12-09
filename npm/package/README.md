# @thinkthinking/cli

面向 **LLM Agent、自动化脚本与开发者** 的本地 CLI 工具箱。把 **Markdown 一键转成微信公众号兼容 HTML** 并直接**发布草稿**，也可切换本机 Codex 的 OpenAI / ZenMux 配置和刷新模型列表。所有命令输出统一 JSON envelope，便于 Claude Code、Codex 等 Agent 或脚本稳定解析。

## 安装

```bash
npm install -g @thinkthinking/cli
```

本 npm 包是 Go 二进制的分发壳：通过 `optionalDependencies` 把各平台二进制拆成独立子包（`@thinkthinking/cli-darwin-arm64` 等），npm 安装时**自动只下载匹配你系统的那一个**，装完即用——无 postinstall、无运行时下载，运行时**不依赖 Node**。

## 快速开始

```bash
thinkthinking init
thinkthinking config set wechat.app_id     wx_your_appid
thinkthinking config set wechat.app_secret your_appsecret

# Markdown → 微信公众号 HTML
thinkthinking wechat convert article.md

# 一步发布为草稿（按后缀自动转换 + 上传正文图片与封面）
thinkthinking wechat post article.md \
  --title "标题" --author "你的名字" --cover cover.jpg
```

> 若在极少数环境下安装时带了 `--no-optional` / `--omit=optional`，平台子包会被跳过、命令会报「找不到平台二进制」。此时去掉该参数重装即可，或用 [GitHub Releases](https://github.com/thinkthinking/cli/releases) 的一键脚本安装。

## 管理 Codex

```bash
thinkthinking codex                            # 终端内逐级选择
thinkthinking codex auth zenmux --dry-run       # 先预演；去掉 --dry-run 后切换
thinkthinking codex refresh-models zenmux       # 只刷新模型列表
thinkthinking codex auth openai                 # 从 CODEX_HOME/auth.json.bck 离线恢复
```

默认使用 `~/.codex`；也可设置 `CODEX_HOME`。ZenMux 刷新需要网络和支持 `debug models` 的 Codex CLI，实际使用模型时需提供 `ZENMUX_API_KEY`。切换前退出 Codex，完成后重新启动。完整选项与备份说明见 [GitHub 仓库](https://github.com/thinkthinking/cli#管理-codex)。

## License

MIT
