# thinkthinking

**简体中文** · [English](README.md)

> 面向 **LLM Agent、自动化脚本与开发者** 的本地 CLI 工具箱。把 **Markdown 一键转成微信公众号兼容 HTML** 并直接**创建草稿**。人可以用英文交互界面或直接敲命令，脚本和 Agent 可以读取稳定的 JSON。

[![release](https://img.shields.io/github/v/release/thinkthinking/cli)](https://github.com/thinkthinking/cli/releases)
[![license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

![thinkthinking 终端工作台：多选技能、选择项目或全局目录、核对来源并查看安装进度](assets/thinkthinking-tui.gif)

运行 `thinkthinking` 打开工作台，或用 `thinkthinking skills` 直接进入[技能选择页](#安装-skills)。动图由新版 TUI 实际渲染帧制作，安装路径和结果为演示示例。

`thinkthinking` 是一个 Go 编写的单文件二进制 CLI，提供技能安装、微信公众号、Codex、Claude Code 和 DeepSeek Harness 管理工具：

- **`codex`** — 交互式或直接切换 OpenAI / ZenMux，或仅刷新 Codex 的 ZenMux 模型列表。
- **`claude`** — 将 ZenMux 支持的全部 Anthropic 协议模型同步到 Claude Code 的 `/model` 菜单。
- **`dsh`** — 为 DeepSeek Harness 配置 ZenMux 的 Anthropic Messages 接口，或只刷新模型列表。
- **`skills`** — 从 GitHub 获取最新技能清单，批量安装到当前项目或全局目录。
- **`convert`** — Markdown → 微信公众号兼容 HTML（CJK 自动空格、列表转 section、外链转脚注、暗黑模式、`:::` 容器块、120 字节摘要等修复一应俱全）。
- **`draft`** — 一步发布草稿：自动转换 → 上传正文本地图片并回填 URL → 上传封面 → 写入草稿箱。

转换逻辑移植自经过实战验证的 [wewrite](https://github.com/oaker-io/wewrite) pipeline。终端直接执行默认输出易读文本，管道或 `--json` 使用原有 JSON 协议。

---

## 安装与更新

### 安装（macOS / Linux）

```bash
curl -fsSL https://raw.githubusercontent.com/thinkthinking/cli/master/scripts/install.sh | bash
```

脚本从 GitHub Releases 下载并校验预编译的二进制，支持 x86-64 和 ARM64。默认安装到 `~/.local/bin`，不需要 Go、Node.js 或 `sudo`。

验证安装：

```bash
thinkthinking --version
```

如果提示找不到命令，或者仍指向旧版本，把以下一行加入 `~/.zshrc` 或 `~/.bashrc`，然后重新打开终端：

```bash
export PATH="$HOME/.local/bin:$PATH"
```

### 更新

```bash
thinkthinking upgrade --check  # 只检查版本，不安装
thinkthinking upgrade          # 原地更新当前运行的原生二进制
```

`upgrade`（别名 `update`）适用于 macOS / Linux 原生安装，也支持自定义安装路径。它会校验 GitHub Release 归档的 SHA-256，并检查新二进制的版本，通过后才原子替换。不降级，也不会修改用户配置。需要机器可读结果时，可用 `thinkthinking upgrade --check --json`。

如果当前版本还没有 `upgrade` 命令，先用安装脚本更新一次：

```bash
curl -fsSL https://raw.githubusercontent.com/thinkthinking/cli/master/scripts/install.sh | bash -s -- --update
```

只替换现有二进制，不修改用户配置。默认更新 `~/.local/bin/thinkthinking`；如果该位置没有安装，也会检查旧脚本使用的 `/usr/local/bin`。如果旧目录不可写，可以运行上面的安装命令迁到用户目录，再按提示调整 `PATH`。

如果之前用了自定义目录，更新时请指定同一路径，例如：

```bash
curl -fsSL https://raw.githubusercontent.com/thinkthinking/cli/master/scripts/install.sh | THINKTHINKING_INSTALL_DIR="$HOME/bin" bash -s -- --update
```

需要固定版本时，在 `bash` 前设置 `THINKTHINKING_VERSION`（例如 `THINKTHINKING_VERSION=v0.1.5 bash`）。

**其他平台与已有安装**：原生 Windows（x86-64）可到 [GitHub Releases](https://github.com/thinkthinking/cli/releases) 下载对应的 `.zip`。通过 [npm](https://www.npmjs.com/package/@thinkthinking/cli) 等包管理器安装时，请继续用原包管理器更新（npm：`npm install -g @thinkthinking/cli@latest`）。原生更新命令和安装脚本都不会接管包管理器安装。

---

## 三种使用方式

| 使用场景 | 用法 |
|---|---|
| 在终端探索工具 | 输入 `thinkthinking` 或 `thinkthinking tui`。↑/↓（或 j/k）选择，Enter 确认，Esc 返回，q 退出菜单。 |
| 已知要做什么 | 直接运行 `thinkthinking convert article.md` 等命令，显示摘要、路径和可操作的错误，而不是一屏 JSON。 |
| 脚本和 Agent | stdout 进入管道时自动输出 JSON；PTY 中用 `--json` 固定格式，`--pretty` 输出缩进 JSON。`--text` 可强制在管道中输出文本。 |

工作台首页显示完整的 `thinkthinking` 渐变字标，光影划过时即可操作；小窗口使用单行全名。进入 **WeChat publishing**（或直接运行 `thinkthinking wechat`）即可转换 Markdown、预览或保存 HTML、创建草稿、设置默认主题、查看配置与路径或初始化配置。**Codex config**、**Claude Code config** 和 **DeepSeek Harness config** 三个菜单结构一致（配置供应商、刷新 ZenMux 模型、浏览全部模型、查看状态），终端不小于 40×20 时会显示对应产品的图标。

选择供应商或刷新模型后按 Enter 立即执行。创建草稿前仍会展示摘要，默认选项是返回编辑。结果页可上下滚动，Enter 回到入口。非交互场景不会弹出菜单。

## 快速开始

本地转换不需要微信公众号凭证：

```bash
thinkthinking convert article.md --output article.html
```

要创建草稿，先准备[微信公众号凭证](#微信公众号配置流程)：

```bash
# 1. 初始化用户配置 ~/.thinkthinking/config.yaml
thinkthinking init

# 2. 配置微信公众号凭证
thinkthinking config set wechat.app_id     wx_your_appid
thinkthinking config set wechat.app_secret your_appsecret

# 3. 一步发布为草稿（自动转换 + 上传正文图片与封面）
thinkthinking draft article.md \
  --title "文章标题" --author "你的名字" --cover cover.jpg
```

---

## 命令一览

| 命令 | 说明 |
|------|------|
| `thinkthinking tui` | 打开英文键盘工作台 |
| `thinkthinking -v` / `--version` | 输出版本信息 |
| `thinkthinking init [--local] [--force]` | 创建用户级（或项目级）配置 |
| `thinkthinking config path` | 输出配置文件路径与加载状态 |
| `thinkthinking config get <key>` | 读取配置项 |
| `thinkthinking config set <key> <value>` | 设置配置项 |
| `thinkthinking config list` | 输出完整配置（敏感字段脱敏） |
| `thinkthinking wechat` | 打开微信公众号工作台 |
| `thinkthinking convert <file>` | Markdown → 微信公众号 HTML；使用 `-` 从标准输入读取 |
| `thinkthinking draft <file>` | 发布微信公众号草稿 |
| `thinkthinking codex` | 在终端逐级选择操作、供应商 |
| `thinkthinking codex switch zenmux\|openai` | 切换 Codex 的供应商配置，不执行登录 |
| `thinkthinking codex refresh` | 只更新 ZenMux 模型列表，不切换供应商 |
| `thinkthinking codex models` | 在线查看 Codex 可用的 ZenMux 模型列表，不写文件 |
| `thinkthinking codex status` | 查看本地供应商、模型目录和认证文件是否存在 |
| `thinkthinking claude` | 打开 Claude Code 工作台 |
| `thinkthinking claude models` | 在线查看 ZenMux 的完整 Anthropic 模型列表，不写文件 |
| `thinkthinking claude switch zenmux` | 配置 ZenMux 并同步 `/model` 菜单 |
| `thinkthinking claude refresh` | 只同步模型菜单，不修改连接配置 |
| `thinkthinking claude status` | 查看本地网关配置和菜单模型数量 |
| `thinkthinking dsh` | 打开 DeepSeek Harness 工作台 |
| `thinkthinking dsh switch zenmux` | 配置 ZenMux 并同步模型，不切换默认模型 |
| `thinkthinking dsh refresh` | 仅更新已有 ZenMux 供应商的模型列表 |
| `thinkthinking dsh models` | 在线查看 DeepSeek Harness 可用的 ZenMux 模型列表，不写文件 |
| `thinkthinking dsh status [--patch-file <文件>]` | 查看本地补丁中的 ZenMux 配置和模型数量 |
| `thinkthinking skills` | 交互式多选技能并确认安装范围 |
| `thinkthinking skills list` | 读取当前技能清单，不执行安装 |
| `thinkthinking skills install --scope project\|global <名称...>` | 指定名称直接安装，全部安装用 `--all` 代替名称 |
| `thinkthinking skills installed [--scope project\|global]` | 查看已装技能和 Claude Code 链接，默认列出两种范围 |
| `thinkthinking skills update --scope project\|global <名称...>` | 从记录的来源刷新指定技能，`--dry-run` 可预览 |
| `thinkthinking skills remove --scope project\|global <名称...>` | 默认预览；加 `--yes` 确认移除 |
| `thinkthinking doctor` | 检查 CLI 安装、PATH、本地配置和依赖 |
| `thinkthinking completion <shell>` | 生成 Bash、Zsh、Fish 或 PowerShell 补全脚本 |
| `thinkthinking upgrade [--check]` | 更新原生 CLI，或只检查版本（别名：`update`） |
| `thinkthinking uninstall [--yes]` | 预览卸载；加 `--yes` 只删除当前原生二进制 |

全局 flags：`--text` `--json` `--config` `--pretty` `--quiet` `--no-color` `--trace-id` `--verbose`。

> 提示：Agent 可对任意命令加 `-h` 查看完整用法与示例，例如 `thinkthinking wechat -h`、`thinkthinking draft -h`。

### 诊断、补全和卸载

`thinkthinking doctor` 只读、不联网：显示当前二进制和 PATH 中的其他入口，检查 Node/npm/npx/Git 及本地配置，不输出密钥。`codex status` 读取根配置（不判断 profile 覆盖或进程实际状态），`claude status` 检查用户配置和 Shell，`dsh status` 读取指定的补丁文件；三者只报告凭证或认证文件是否存在，不验证有效性。

使用 Zsh 时，运行 `thinkthinking completion zsh --help` 查看如何启用补全；也可把 `zsh` 换成 `bash`、`fish` 或 `powershell`。启用后可补全技能名、范围、供应商、配置键、主题和常用文件参数。按 Tab 不会联网查询技能目录，而是使用内置快照或你指定的本地清单文件。

运行 `thinkthinking uninstall` 先确认二进制路径；macOS / Linux 原生安装加 `--yes` 才会删除。配置、Skills 和 shell 设置都会保留。npm 安装请用 `npm uninstall -g @thinkthinking/cli`（或原包管理器的等价命令）；Windows 原生版请在退出程序后手动删除二进制。

### 安装 Skills

进入 **Install skills** 或运行 `thinkthinking skills`。清单按 thinkthinking、zenmux、Cloudflare、Vercel、UI Design 分组，默认全选。绿色实心圆 ● 表示选中，空心圆 ○ 表示未选中。↑/↓ 移动，**空格**切换单项，**a** 全选或清空，**r** 重新加载，**Enter** 继续。

1. 选择 **Current project**（当前工作目录下的 `.agents/skills/`）或 **Global**（`~/.agents/skills/`）。
2. 核对两个安装路径、技能来源和整包展开后的数量，按 Tab 查看整包明细，确认后按 Enter 安装。Esc 返回；安装中按 Esc 停止，已完成的安装会保留。
3. 只有安装功能需要 Node.js ≥22.20、npm/npx 和 Git。交互菜单和直接命令都使用 `npx skills@1.10.1 add` 的 `--agent universal claude-code` 选项，不会自动分发给所有 Agent。

每项技能只在 `.agents/skills/<名称>` 存一份，Claude Code 通过 `.claude/skills/<名称>` 的软链接读取（Windows 使用目录联接）。全局安装以用户主目录为基准；如果设置了 `CLAUDE_CONFIG_DIR`，全局链接会放在该目录的 `skills/` 下。

只安装你信任的来源，`.agents/skills` 中的同名技能可能被替换。如果 Claude Code 已有同名独立技能或指向其他位置的链接，CLI 会跳过该项并报告冲突。若安装器未建链或退回到复制模式，CLI 会报告安装不完整。

在限定使用 pnpm 等包管理器的项目中，无需修改 `package.json`。CLI 用临时 `--prefix` 启动 `npx`，仍在当前工作目录安装项目技能。项目级 `.npmrc` 不会用于下载安装器；如需自定义 npm 镜像，请使用用户级配置或 `npm_config_registry` 环境变量。

脚本可直接指定范围和名称，跳过交互确认：

```bash
thinkthinking skills list
thinkthinking skills install --scope project vibe-writing frontend-design
thinkthinking skills install --scope global zenmux-context
thinkthinking skills install --scope project void cloudflare
thinkthinking skills install --scope project vercel-react-best-practices web-design-guidelines
```

**维护清单无需发版**：修改 [catalog.json](internal/core/skills/catalog.json) 并推送到 `master`。每次打开模块都会请求 GitHub 最新版本；GitHub 不可用时会标明正在使用内置快照。可用 `THINKTHINKING_SKILLS_CATALOG` 指定本地 JSON 或 HTTPS 地址进行测试。

清单中的 `name` 是唯一技能名，`source` 是 GitHub `owner/repo` 或 HTTPS 地址。提供 `/.well-known/agent-skills/index.json` 的站点可用 `"bundle": true` 声明整包。一个整包可能包含数十个技能；同名时以单独列出的来源为准，取消勾选的独立技能也不会从整包里装回来。

### 管理已安装的 Skills

```bash
thinkthinking skills installed                       # 查看项目和全局技能
thinkthinking skills update --scope project cloudflare --dry-run
thinkthinking skills update --scope project cloudflare
thinkthinking skills remove --scope project cloudflare        # 预览
thinkthinking skills remove --scope project cloudflare --yes  # 确认移除
```

更新和移除都须指定范围及确切名称。`update` 按锁文件记录的 HTTPS 来源和 ref 刷新，不会改用当前目录清单里的新来源。未登记的技能、独立的 Claude Code 技能或冲突链接不会被改动；项目技能内容有本地改动或无法核验时也会拒绝操作。全局锁文件无法校验本地改动，更新或移除前请先备份定制内容。移除只处理指定的通用技能目录、对应的 Claude Code 链接和锁文件条目，不遍历其他 Agent 目录。

### Codex 配置

```bash
thinkthinking codex                       # 交互选择操作；q 退出
thinkthinking codex switch zenmux         # 验证成功后才切换
thinkthinking codex refresh               # 只刷新；不会切换供应商或恢复认证
thinkthinking codex switch openai         # 从 auth.json.bck 恢复，不联网
thinkthinking codex switch openai --auth-file /private/path/openai.json
```

- **安装检测**：支持 Codex Desktop 或 CLI。切换和刷新前会检查 `~/.codex/config.toml`（设置了 `CODEX_HOME` 时检查该目录下的 `config.toml`）。缺少文件时，请先安装并启动 Codex，或检查目录设置；工具不会自动创建该文件。全局 `thinkthinking --config` 指工具箱的 YAML，不是 Codex 的 TOML。切换前请退出 Codex，完成后重新启动。
- **ZenMux**：需要联网获取公开模型列表。按文本输入/输出、Responses 协议和工具能力筛选。只装 Desktop 时使用 ZenMux 原始模型 ID；如果有本机 Codex CLI（可用 `CODEX_BIN` 指定），还会通过 `codex debug models` 匹配内置模型并试加载，校验失败时保留旧目录。即使已是 ZenMux，`switch zenmux` 也会刷新。实际调用模型时请在启动 Codex 的环境中设置 `ZENMUX_API_KEY`；工具不读取 `.env`、不写入 Key，也不执行登录。见 [ZenMux 的 Codex 接入指南](https://docs.zenmux.ai/zh/best-practices/codex)。
- **配置与权限**：默认仅写 `model_provider`、`model_catalog_json` 和 `[model_providers.zenmux]` 的接入字段，保留模型选择、沙箱、审批和其他设置。如果确实需要参考脚本完整的八项预设，可显式传 `switch zenmux --full-access-preset`。**这会设置 `approval_policy="never"` 和 `sandbox_mode="danger-full-access"`，切回 OpenAI 不会撤销。**
- **OpenAI**：默认从 `CODEX_HOME/auth.json.bck` 恢复 `auth.json`，只移除 ZenMux 的顶层选择器；不会删除模型目录或 provider 段。请自行准备可信的 OpenAI 认证备份（或指定 `--auth-file`）；备份缺失或不是非空 JSON 对象时不会写入任何账户文件。若已有其他供应商处于选中状态，会拒绝覆盖。切换前后不应提交或分享认证文件及其备份。
- **结果与备份**：默认目录为 `CODEX_HOME/model-catalogs/zenmux.json`，同目录保存 `.source.json` 来源快照；单独刷新可用 `--output <文件>` 改写目标，不会更新 Codex 配置引用。账户文件有变化才创建私有 `.bak.*` 备份并逐文件替换，失败时回滚；若目录已刷新而账户写入失败，错误会明确说明。非交互环境须写全命令；不会等待键盘输入。

### Claude Code 配置

```bash
thinkthinking claude models             # 查看公开模型目录，无需密钥
thinkthinking claude refresh            # 已在 Shell 或用户配置中接入 ZenMux 时用这条
thinkthinking claude switch zenmux      # 尚未接入时用这条，同时配置网关和菜单
thinkthinking claude status
```

- 重启 Claude Code **2.1.242 或更高版本**，输入 `/model` 选择模型。[网关自动发现](https://code.claude.com/docs/en/llm-gateway-protocol#model-discovery)会按 ID 过滤模型，所以 CLI 把 [ZenMux Anthropic 接口](https://zenmux.ai/api/anthropic/v1/models)返回的全部模型按原始 ID 写入 [`modelPicker.options`](https://code.claude.com/docs/en/settings-reference#modelpicker)。不修改默认模型或 `availableModels`。实际可选范围仍受托管配置和账户权限限制。
- 已按 [ZenMux 官方指南](https://zenmux.ai/docs/zh/best-practices/claude-code.html)配置 Shell 的用户只需 **refresh**，保留现有认证。新用户用 **switch zenmux** 设置 `ANTHROPIC_BASE_URL`，通过 [`apiKeyHelper`](https://code.claude.com/docs/en/settings-reference#apikeyhelper) 在运行时读取 `ZENMUX_API_KEY`，不会复制密钥或替换其他 helper。新配置在 Claude Code 内置空 `ANTHROPIC_API_KEY`、`ANTHROPIC_AUTH_TOKEN`，避免误用 Shell 中的其他凭证，不改 Shell 文件；同时在 `env` 中默认写入 `CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS=1`、`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` 和 `CLAUDE_CODE_ATTRIBUTION_HEADER=0`（若已手动设置则保留原值）。
- 默认写入 `~/.claude/settings.json`，尊重 `CLAUDE_CONFIG_DIR`。可用 `--settings-file <路径>` 写入单独的文件，再用 `claude --settings <路径>` 加载；项目级配置不能设置该菜单。已有文件变更前会创建私有 `.bak.*` 备份。默认隐藏内置模型，保留手工添加的选项，只替换描述为 `ZenMux · <模型 ID>` 的条目。`status` 统计整个菜单的配置项数，含手工项。`claude-code` 是 `claude` 的别名。

### DeepSeek Harness 配置

```bash
thinkthinking dsh switch zenmux            # 配置接入并同步模型
thinkthinking dsh refresh                  # 只刷新已有模型列表
thinkthinking dsh refresh --patch-file ./cordis.patch.yml
```

- `switch zenmux` 在 `llm-pi-ai` 的 `config.providers.zenmux` 下设置 `displayName: ZenMux`、`api: anthropic-messages`、`baseURL: https://zenmux.ai/api/anthropic` 和 `apiKeyEnv: ZENMUX_API_KEY`。刷新无需密钥，调用模型时请确保 DSH 能获取 `ZENMUX_API_KEY`。
- `refresh` 仅替换整个 `models` 列表，包括手工修改的模型项。按 [ZenMux 接口](https://zenmux.ai/api/anthropic/v1/models) 顺序同步 ID、名称、上下文、输出上限和 DSH 支持的 `text` / `image` 输入。缺失的上限使用 DSH 默认值。所有模型统一使用 `off: null`、`low: low`、`medium: medium`、`high: high`。
- 两条命令默认编辑 `~/.dsh/profiles/desktop/cordis.patch.yml`，可用 `--patch-file` 指定其他文件。已有文件发生变化时先创建同目录的私有 `.bak.*` 备份。两条命令都不修改其他供应商或默认模型。

### convert

正文文件作为位置参数传入，使用 `-` 从标准输入读取：

```bash
thinkthinking convert article.md
thinkthinking convert article.md --output dist/article.html
thinkthinking convert article.md --theme midnight
thinkthinking convert - < article.md
```

内置主题：`default`、`minimal`、`midnight`、`newspaper`、`tech-modern`。
可在 `~/.thinkthinking/themes/` 或 `./.thinkthinking/themes/` 放置同名 YAML 覆盖内置主题。

兼容增强（默认开启，可用 flag 关闭）：

- `--no-darkmode` 关闭暗黑模式属性注入
- `--no-footnotes` 关闭外链转脚注
- `--no-containers` 关闭 `:::callout` / `:::timeline` / `:::dialogue` / `:::quote` / `:::highlight` / `:::summary` 容器块

#### 如何把内容正确放进公众号编辑器

> ⚠️ **不要把 `convert` 打印的 HTML 文本直接复制粘贴进公众号**——会显示成 HTML 源码，而非排版。

原因：微信编辑器只有在系统剪贴板携带 **`text/html` 富文本类型**时才会渲染粘贴内容。终端里 `convert | pbcopy` 或从 `.html` 文件复制，剪贴板只有纯文本（`text/plain`），微信便把标签当字面量插入。转换出的 HTML 本身是正确、微信兼容的——问题只在「怎么投递」。三种正确方式：

| 方式 | 命令 | 适用场景 |
|------|------|----------|
| **剪贴板**（仅 macOS） | `convert --copy` | 终端最快：写入富文本剪贴板，到公众号 `Cmd+V` 直接渲染 |
| **浏览器预览页**（全平台） | `convert --preview` | 最稳：打开预览页肉眼校对排版，点“Copy for WeChat” 按钮再粘贴 |
| **草稿 API**（推荐给 Agent） | `draft` | 全自动：直接写进公众号草稿箱，无需剪贴板，见下节 |

```bash
# macOS：转换并写入剪贴板，然后去公众号 Cmd+V
thinkthinking convert article.md --copy

# 任意平台：生成预览页并打开浏览器，页面内一键复制
thinkthinking convert article.md --preview
```

- `--copy` 成功后 JSON 含 `"copied": true`；非 macOS 返回 `PLATFORM_NOT_SUPPORTED`，请改用 `--preview` 或 `--output`。
- `--preview` 成功后 JSON 含 `preview_path`（预览文件路径）与 `opened`（是否成功唤起浏览器）。
- `--copy` / `--preview` / `--output` 可叠加使用。

### draft

把一篇文章发布为草稿。正文文件作为位置参数传入，**按后缀自动判断类型**——`.md` / `.markdown` 自动转换，`.html` / `.htm` 直接当正文。`--title`、`--author`、`--cover` 三者必填。

```bash
# 从 Markdown（自动转换 + 上传正文本地图片）
thinkthinking draft article.md \
  --title "标题" --author "你的名字" --cover cover.jpg

# 从已有 HTML（直传，不转换）
thinkthinking draft article.html \
  --title "标题" --author "你的名字" --cover cover.jpg
```

| 参数 | 必填 | 说明 |
|------|:---:|------|
| `<file>` | ✅ | 正文文件，按后缀自动判断：`.md`/`.markdown` 转换，`.html`/`.htm` 直传 |
| `--title` | ✅ | 文章标题 |
| `--author` | ✅ | 作者 |
| `--cover` | ✅ | 本地封面图路径，上传为 `thumb_media_id` |
| `--theme, -t` | | 主题名（仅 `.md` 正文生效，默认读配置） |
| `--digest` | | 摘要（默认用转换生成的摘要） |
| `--no-upload-images` | | 禁用正文本地图片自动上传 |

- 正文中的**本地图片**会自动上传到微信并回填 URL；远程 `http(s)` 图片跳过。
- 执行前自动进行凭证预检，缺失时返回结构化 `WECHAT_AUTH_ERROR` 并附配置路径与环境变量提示。

---

## 微信公众号配置流程

本地转换不需要凭证；用 `draft` 创建草稿前，需要先在微信公众平台获取凭证并配置到本地。

### 1. 获取 AppID 与 AppSecret

1. 登录 [微信公众平台](https://mp.weixin.qq.com/)，进入「设置与开发 → 基本配置」。
2. 获取或重置 `AppID`、`AppSecret`（**AppSecret 仅展示一次，请立即保存**）。
3. 在「基本配置」中配置 **IP 白名单**：将调用机器的公网出口 IP 加入白名单，否则 access_token 与后续接口会被拒绝。
4. 进入「设置与开发 → 接口权限」，确认以下接口可用：素材管理、草稿箱、发布能力。

### 2. 配置本地凭证

#### 方式一：CLI 写入（推荐）

```bash
thinkthinking init
thinkthinking config set wechat.app_id     wx_your_appid
thinkthinking config set wechat.app_secret your_appsecret
thinkthinking config list                   # 验证（敏感字段已脱敏）
```

#### 方式二：手动编辑配置文件

配置就是一个纯文本 YAML 文件，可以直接用任意编辑器打开修改：

```bash
# 先创建配置文件（若还没有）
thinkthinking init

# 查看文件路径
thinkthinking config path

# 直接打开编辑（任选其一）
vim  ~/.thinkthinking/config.yaml
code ~/.thinkthinking/config.yaml      # VS Code
open ~/.thinkthinking/config.yaml      # macOS 用默认程序打开
```

把 `app_id`、`app_secret` 填进去保存即可：

```yaml
wechat:
  app_id: "wx_your_appid"
  app_secret: "your_appsecret"
  default_author: "你的名字"
  default_theme: "default"
```

> 路径固定、跨平台一致——用户级 `~/.thinkthinking/config.yaml`，项目级 `./.thinkthinking/config.yaml`（用 `thinkthinking init --local` 创建）。

#### 方式三：环境变量（适合 CI/CD）

```bash
export WECHAT_APP_ID=wx_your_appid
export WECHAT_APP_SECRET=your_appsecret
```

### 3. 验证配置

```bash
thinkthinking config list    # 查看当前配置（敏感字段脱敏）
thinkthinking config path    # 查看配置文件路径与加载状态
```

> **参考链接**：[微信公众平台](https://mp.weixin.qq.com/) · [开发概述](https://developers.weixin.qq.com/doc/offiaccount/Getting_Started/Overview.html) · [获取 access_token](https://developers.weixin.qq.com/doc/offiaccount/Basic_Information/Get_access_token.html) · [新增草稿](https://developers.weixin.qq.com/doc/offiaccount/Draft_Box/Add_draft.html)

---

## 配置

配置文件固定路径（跨平台一致）：

- 用户级：`~/.thinkthinking/config.yaml`
- 项目级：`./.thinkthinking/config.yaml`

优先级（高 → 低）：`CLI flags > 环境变量 > 项目配置 > 用户配置 > 默认值`。

完整示例：

```yaml
wechat:
  app_id: ""
  app_secret: ""
  access_token: ""
  default_author: "thinkthinking"
  default_theme: "default"

output:
  pretty: false
  quiet: false
```

### 环境变量

凭证可通过环境变量提供（优先级高于配置文件）：

| 环境变量 | 对应配置 |
|----------|----------|
| `WECHAT_APP_ID` | `wechat.app_id` |
| `WECHAT_APP_SECRET` | `wechat.app_secret` |
| `WECHAT_ACCESS_TOKEN` | `wechat.access_token` |
| `WECHAT_AUTHOR` | `wechat.default_author` |
| `WECHAT_THEME` | `wechat.default_theme` |

---

## JSON 输出规范

使用管道、`--json` 或 `--pretty` 时，命令结果输出统一 envelope。**JSON 走 stdout，日志/警告走 stderr**，Agent 可稳定 parse stdout。

成功：

```json
{ "ok": true, "data": { }, "error": null }
```

失败：

```json
{ "ok": false, "data": null, "error": { "code": "WECHAT_AUTH_ERROR", "message": "...", "details": { } } }
```

错误码：`INVALID_INPUT` `CONFIG_ERROR` `FILE_NOT_FOUND` `MARKDOWN_CONVERT_ERROR` `WECHAT_AUTH_ERROR` `WECHAT_API_ERROR` `NETWORK_ERROR` `PLATFORM_NOT_SUPPORTED` `INTERNAL_ERROR`。

---

## 架构

```
cmd/thinkthinking        # 入口
internal/
  cli/                   # 参数解析 → 调 service → 输出 JSON
  app/                   # Application Container（装配所有 service）
  core/
    wechat/              # 转换 pipeline、草稿服务、微信 client（含内嵌主题）
    output/              # 统一 JSON envelope
  config/                # 配置加载/读写（koanf 多源合并）
  logging/ storage/ server/ tui/ version/
```

核心能力沉淀在 `internal/core`，CLI 只是入口之一。工作台与直接命令复用同一套服务。

---

## Roadmap

- [x] 英文 Bubble Tea 工作台（方向键导航、表单、操作确认与结果页）
- [ ] Local API server / GUI（复用 core service）
- [ ] MCP server（让 Agent 直接调用 thinkthinking tools）
- [ ] 小绿书（图片消息）草稿
- [ ] 更多个人工具：文章处理、内容发布、文件转换、AI 辅助写作、知识库整理

---

## 开发

源码开发需要 Go；`make build` 的产物位于 `bin/thinkthinking`。

```bash
make build      # 构建
make test       # 测试
make lint       # gofmt 检查 + go vet
make fmt        # 格式化
make snapshot   # 本地试构建跨平台产物
```

## 发版

推送到 `master` 会自动触发 GitHub Actions 的 `release` workflow。workflow 根据上次 tag 以来的 Conventional Commits 自动判断版本号（breaking → major，`feat` → minor，其余 → patch），更新 `npm/package/package.json` 的版本号、根据上次 tag 以来的提交更新 `CHANGELOG.md`、提交改动并创建与版本号一致的 `vX.Y.Z` tag，随后在同一个 run 中执行 GoReleaser 和 npm 发布。如果本次推送只有不面向用户的提交（如 `docs`、`chore`、`ci`、`test`、`build`、`style`），则跳过发版。

也可以在 GitHub 页面手动运行 workflow（选择 `master` 分支并选择 `patch`、`minor` 或 `major`），或直接在 `version` 输入框中填写版本号，或先手动修改 `npm/package/package.json` 的版本；tag 会始终与版本号一致。手动推送 `vX.Y.Z` tag 仍会触发构建和发布。

## License

[MIT](LICENSE)
