package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/clipboard"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/core/wechat"
)

// newWeChatConvertCmd 实现 `thinkthinking wechat convert`。
func newWeChatConvertCmd() *cobra.Command {
	var (
		input     string
		out       string
		stdin     bool
		theme     string
		noDark    bool
		noFoot    bool
		noCont    bool
		doCopy    bool
		doPreview bool
	)

	cmd := &cobra.Command{
		Use:   "convert [file]",
		Short: "Convert Markdown to WeChat-ready HTML",
		Long:  `Convert a local Markdown file without WeChat credentials. Use --preview for a browser preview, -o to write a file, or --json to read data.html.`,
		Example: `  thinkthinking convert article.md --preview
  thinkthinking convert article.md -o article.html
  thinkthinking convert - --json < article.md`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// 位置参数（若有）覆盖 --input：thinkthinking wechat convert article.md
			if len(args) == 1 {
				input = args[0]
			}
			// 读取 Markdown 来源：位置参数/--input 或 --stdin。
			markdown, srcLabel, aerr := readMarkdownSource(cmd, input, stdin)
			if aerr != nil {
				return aerr
			}

			// 主题：flag > 配置默认。
			if theme == "" {
				theme = services(cmd).Config.WeChat.DefaultTheme
			}

			opts := wechat.DefaultConvertOptions()
			opts.DarkMode = !noDark
			opts.Footnotes = !noFoot
			opts.Containers = !noCont

			result, err := services(cmd).Converter.Convert(cmd.Context(), wechat.ConvertInput{
				Markdown:  markdown,
				ThemeName: theme,
				Options:   opts,
			})
			if err != nil {
				// 主题不存在属于用户输入问题，归类为 INVALID_INPUT。
				if errors.Is(err, wechat.ErrThemeNotFound) {
					return output.New(output.CodeInvalidInput, err.Error())
				}
				return output.Wrap(err, output.CodeMarkdownConvert)
			}

			// 基础 data 字段，所有路径共用。
			data := map[string]any{
				"input":  srcLabel,
				"title":  result.Title,
				"digest": result.Digest,
				"theme":  result.ThemeName,
				"images": result.Images,
			}
			warnings := result.Warnings

			// html 字段策略：指定 --output 时写文件并省略完整 html（防止 JSON 过大），
			// 否则把 html 带在返回里。--copy / --preview 只新增字段，不改变既有取值。
			if out != "" {
				if !stdin && input != "-" {
					source, e1 := os.Stat(input)
					dest, e2 := os.Stat(out)
					if e1 == nil && e2 == nil && os.SameFile(source, dest) {
						return output.New(output.CodeInvalidInput, "output would overwrite the source Markdown file; choose a different path")
					}
				}
				if werr := writeOutputFile(out, result.HTML); werr != nil {
					return output.Wrap(werr, output.CodeInternalError)
				}
				data["output"] = out
				data["html_path"] = out
			} else {
				data["html"] = result.HTML
			}

			// --copy：把 HTML 以 text/html flavor 写入系统剪贴板（仅 macOS）。
			if doCopy {
				plain := wechat.HTMLToPlainText(result.HTML)
				if cerr := services(cmd).Clipboard.WriteHTML(cmd.Context(), result.HTML, plain); cerr != nil {
					if errors.Is(cerr, clipboard.ErrUnsupported) {
						return output.New(output.CodePlatformNotSupported, "--copy is only available on macOS").
							WithDetails(map[string]any{
								"platform": runtime.GOOS,
								"hint":     "Use --preview to copy from a browser or -o to write HTML",
							})
					}
					return output.Wrap(cerr, output.CodeInternalError)
				}
				data["copied"] = true
			}

			// --preview：生成预览页写临时文件并打开浏览器（打开失败仅告警，不致命）。
			if doPreview {
				page, perr := services(cmd).Preview.Render(result.HTML, result.Title)
				if perr != nil {
					return output.Wrap(perr, output.CodeInternalError)
				}
				previewPath, perr := writeTempPreview(page)
				if perr != nil {
					return output.Wrap(perr, output.CodeInternalError)
				}
				data["preview_path"] = previewPath
				opened := true
				if oerr := services(cmd).Preview.Open(previewPath); oerr != nil {
					opened = false
					warnings = append(warnings, "Open the preview manually: "+previewPath+" ("+oerr.Error()+")")
				}
				data["opened"] = opened
			}

			data["warnings"] = warnings
			return services(cmd).Output.Success(data)
		},
	}

	f := cmd.Flags()
	f.StringVarP(&input, "input", "i", "", "Markdown input file (or use the positional path)")
	f.StringVarP(&out, "output", "o", "", "Write HTML to this file")
	f.BoolVar(&stdin, "stdin", false, "Read Markdown from stdin (also: convert -)")
	f.StringVarP(&theme, "theme", "t", "", "Select a theme")
	f.BoolVar(&noDark, "no-darkmode", false, "Disable dark-mode attributes")
	f.BoolVar(&noFoot, "no-footnotes", false, "Keep external links inline")
	f.BoolVar(&noCont, "no-containers", false, "Disable ::: container blocks")
	f.BoolVar(&doCopy, "copy", false, "Copy rich HTML to the clipboard (macOS)")
	f.BoolVar(&doPreview, "preview", false, "Open a browser preview with a rich-copy button")
	return cmd
}

// readMarkdownSource 按 --stdin / --input 读取 Markdown，返回内容与来源标签。
func readMarkdownSource(cmd *cobra.Command, input string, stdin bool) (string, string, *output.AppError) {
	if stdin || input == "-" {
		data, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", "", output.Wrap(err, output.CodeInvalidInput)
		}
		return string(data), "<stdin>", nil
	}
	if input == "" {
		return "", "", output.New(output.CodeInvalidInput, "missing Markdown input: pass a file as [file] or --input, or use --stdin")
	}
	data, err := os.ReadFile(input)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", output.Newf(output.CodeFileNotFound, "input file not found: %s", input)
		}
		return "", "", output.Wrap(err, output.CodeInvalidInput)
	}
	return string(data), input, nil
}

// writeOutputFile 写 HTML 到指定路径，自动创建父目录。
func writeOutputFile(path, content string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// writeTempPreview 把预览页 HTML 写入系统临时目录，返回文件路径（供浏览器打开）。
func writeTempPreview(content string) (string, error) {
	f, err := os.CreateTemp("", "thinkthinking-preview-*.html")
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return f.Name(), nil
}
