package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/codex"
	"github.com/thinkthinking/cli/internal/core/output"
	"golang.org/x/term"
)

type codexFlags struct {
	dryRun, preset       bool
	authFile, outputFile string
}

func newCodexCmd() *cobra.Command {
	var flags codexFlags
	run := func(initialAction string) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			action, provider := initialAction, ""
			if len(args) > 0 {
				provider = args[0]
			} else {
				if !terminalFile(cmd.InOrStdin()) || !terminalFile(cmd.ErrOrStderr()) {
					return output.New(output.CodeInvalidInput, "非交互环境请指定完整命令：codex auth zenmux|openai 或 codex refresh-models zenmux")
				}
				var err error
				action, provider, err = codexMenu(cmd.InOrStdin(), cmd.ErrOrStderr(), action, flags.dryRun)
				if errors.Is(err, io.EOF) {
					return container.Output.Success(map[string]bool{"cancelled": true})
				}
				if err != nil {
					return err
				}
			}
			for _, name := range []string{"auth-file", "output"} {
				if f := cmd.Flags().Lookup(name); f != nil && f.Changed {
					v := strings.TrimSpace(f.Value.String())
					if v == "" || strings.HasPrefix(v, "-") {
						return output.Newf(output.CodeInvalidInput, "--%s 需要文件路径；若文件名以 - 开头，请使用 ./ 前缀", name)
					}
				}
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			var result any
			var err error
			switch action {
			case "auth":
				result, err = container.Codex.Auth(ctx, provider, codex.AuthOptions{DryRun: flags.dryRun, AuthFile: flags.authFile, FullAccessPreset: flags.preset})
			case "refresh-models":
				result, err = container.Codex.Refresh(ctx, flags.outputFile, flags.dryRun)
			}
			if err != nil {
				return output.Wrap(err, output.CodeConfigError)
			}
			return container.Output.Success(result)
		}
	}
	cmd := &cobra.Command{
		Use: "codex", Short: "切换 Codex 供应商或刷新 ZenMux 模型列表",
		Long: `管理 CODEX_HOME（默认 ~/.codex）下的 Codex 配置。终端内不带子命令可按提示逐级选择；脚本请写全命令。切换前请关闭使用该配置的 Codex，完成后重新启动。`,
		Example: `  thinkthinking codex
  thinkthinking codex auth zenmux --dry-run
  thinkthinking codex auth openai
  thinkthinking codex refresh-models zenmux`,
		Args: cobra.NoArgs, RunE: run(""),
	}
	cmd.PersistentFlags().BoolVar(&flags.dryRun, "dry-run", false, "预演并校验，不替换账户或模型目录")
	providerArgs := cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs)
	auth := &cobra.Command{
		Use: "auth [zenmux|openai]", Short: "切换供应商配置（不执行登录）",
		Long: `ZenMux：先刷新并校验目录，再配置 Responses provider；不读写 auth.json，使用模型需要 ZENMUX_API_KEY。
OpenAI：离线从 auth.json.bck 或 --auth-file 恢复 auth.json，并移除 ZenMux 选择器。
切换前请关闭 Codex；原文件若被替换会先行备份。`,
		ValidArgs: []string{"zenmux", "openai"}, Args: providerArgs, RunE: run("auth"),
	}
	auth.Flags().StringVar(&flags.authFile, "auth-file", "", "OpenAI 认证备份来源（默认 CODEX_HOME/auth.json.bck）")
	auth.Flags().BoolVar(&flags.preset, "full-access-preset", false, "应用原脚本的六项额外设置（含禁用审批和沙箱）；切回 OpenAI 不撤销")
	refresh := &cobra.Command{
		Use: "refresh-models [zenmux]", Short: "只刷新并校验 ZenMux 模型列表，不切换账户",
		ValidArgs: []string{"zenmux"}, Args: providerArgs, RunE: run("refresh-models"),
	}
	refresh.Flags().StringVarP(&flags.outputFile, "output", "o", "", "指定模型目录文件（默认 CODEX_HOME/model-catalogs/zenmux.json）")
	cmd.AddCommand(auth, refresh)
	return cmd
}

func terminalFile(v any) bool { f, ok := v.(*os.File); return ok && term.IsTerminal(int(f.Fd())) }

// Prompts go to stderr, so interactive and direct commands expose exactly the
// same JSON contract. Empty/invalid input never selects a destructive default.
func codexMenu(in io.Reader, out io.Writer, action string, dryRun bool) (string, string, error) {
	scan := bufio.NewScanner(in)
	choose := func(title string, choices ...[2]string) (string, error) {
		fmt.Fprintln(out, title)
		for i, c := range choices {
			fmt.Fprintf(out, "  %d. %s\n", i+1, c[1])
		}
		for {
			fmt.Fprint(out, "请输入编号或名称（q 取消）：")
			if !scan.Scan() {
				if err := scan.Err(); err != nil {
					return "", err
				}
				return "", io.EOF
			}
			v := strings.ToLower(strings.TrimSpace(scan.Text()))
			if v == "q" {
				return "", io.EOF
			}
			for i, c := range choices {
				if v == strconv.Itoa(i+1) || v == c[0] {
					return c[0], nil
				}
			}
			fmt.Fprintln(out, "无效选项，请重新选择。")
		}
	}
	if action == "" {
		var err error
		action, err = choose("Codex · 选择操作", [2]string{"auth", "auth — 切换供应商配置"}, [2]string{"refresh-models", "refresh-models — 只刷新模型列表"})
		if err != nil {
			return "", "", err
		}
	}
	if dryRun {
		fmt.Fprintln(out, "预演模式：不会替换正式文件。")
	}
	if action == "auth" {
		p, err := choose("选择目标供应商（请先退出 Codex，切换后重启）", [2]string{"zenmux", "ZenMux — 刷新模型后切换，使用 ZENMUX_API_KEY"}, [2]string{"openai", "OpenAI — 从备份恢复本机认证"})
		return action, p, err
	}
	p, err := choose("选择要刷新的模型列表（不修改账户）", [2]string{"zenmux", "ZenMux"})
	return action, p, err
}
