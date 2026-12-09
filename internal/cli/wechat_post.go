package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/core/wechat"
)

// markdownExts / htmlExts 是 post 命令按文件后缀自动判断正文类型的依据。
var (
	markdownExts = map[string]bool{".md": true, ".markdown": true, ".mdown": true, ".mkd": true}
	htmlExts     = map[string]bool{".html": true, ".htm": true}
)

// newWeChatPostCmd 实现 `thinkthinking wechat post`：把一篇文章发布为微信公众号草稿
// （自动转换、上传正文本地图片、上传封面）。
//
// 设计取舍：post 是「发一篇文章」的高频命令，刻意收敛参数——
//   - 正文文件作为位置参数，按后缀自动判断 Markdown / HTML（.md → 转换，.html → 直传），
//     不再要求用户区分 --markdown-file / --html-file。
//   - --title / --author / --cover 三者必填，由 cobra 内置校验给出清晰错误
//     （统一包装成 INVALID_INPUT JSON）。
func newWeChatPostCmd() *cobra.Command {
	var (
		title    string
		theme    string
		author   string
		digest   string
		cover    string
		noUpload bool
	)

	cmd := &cobra.Command{
		Use:     "post <file>",
		Short:   "Create a WeChat draft from Markdown or HTML",
		Long:    `Convert Markdown or use HTML directly, upload local images and the cover, and create a draft (not a public post).`,
		Example: `  thinkthinking draft article.md --title "Field notes" --author Alex --cover cover.jpg`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			file := args[0]
			ext := strings.ToLower(filepath.Ext(file))
			isMarkdown := markdownExts[ext]
			isHTML := htmlExts[ext]
			if !isMarkdown && !isHTML {
				return output.Newf(output.CodeInvalidInput,
					"Unsupported input: %s (use Markdown or HTML)", file)
			}

			// 凭证预检：缺失则返回结构化 WECHAT_AUTH_ERROR（不 panic）。
			if aerr := checkWeChatCredentials(cmd); aerr != nil {
				return aerr
			}

			data, rerr := os.ReadFile(file)
			if rerr != nil {
				if os.IsNotExist(rerr) {
					return output.Newf(output.CodeFileNotFound, "file not found: %s", file)
				}
				return output.Wrap(rerr, output.CodeInvalidInput)
			}

			input := wechat.CreateDraftInput{
				Title:        title,
				Author:       author,
				Digest:       digest,
				CoverImage:   cover,
				UploadImages: !noUpload,
			}

			if isMarkdown {
				input.Markdown = string(data)
				input.MarkdownDir = filepath.Dir(file)
				input.ThemeName = firstNonEmpty(theme, services(cmd).Config.WeChat.DefaultTheme)
				input.ConvertOptions = wechat.DefaultConvertOptions()
			} else {
				input.HTML = string(data)
			}

			result, err := services(cmd).DraftService.CreateDraft(cmd.Context(), input)
			if err != nil {
				return mapWeChatError(err)
			}

			return services(cmd).Output.Success(map[string]any{
				"media_id":        result.MediaID,
				"title":           result.Title,
				"digest":          result.Digest,
				"thumb_media_id":  result.ThumbMediaID,
				"uploaded_images": result.UploadedImages,
				"created":         true,
			})
		},
	}

	f := cmd.Flags()
	f.StringVar(&title, "title", "", "Article title (required)")
	f.StringVar(&author, "author", "", "Article author (required)")
	f.StringVar(&cover, "cover", "", "Local cover image (required)")
	f.StringVarP(&theme, "theme", "t", "", "Theme to use for Markdown input")
	f.StringVar(&digest, "digest", "", "Override the generated summary")
	f.BoolVar(&noUpload, "no-upload-images", false, "Do not upload local body images")

	// 必填约束交给 cobra：校验失败返回的 error 由 Execute() 统一包装成
	// INVALID_INPUT 的 JSON envelope，保持 Agent 契约。
	_ = cmd.MarkFlagRequired("title")
	_ = cmd.MarkFlagRequired("author")
	_ = cmd.MarkFlagRequired("cover")
	return cmd
}

// checkWeChatCredentials 预检凭证：app_id+app_secret 或 access_token 至少一组齐全。
// 返回结构化 WECHAT_AUTH_ERROR，带配置路径与环境变量提示。
func checkWeChatCredentials(cmd *cobra.Command) *output.AppError {
	wc := services(cmd).Config.WeChat
	if wc.AccessToken != "" {
		return nil
	}
	if wc.AppID != "" && wc.AppSecret != "" {
		return nil
	}
	configPath := ""
	if services(cmd).ConfigLoad != nil {
		configPath = services(cmd).ConfigLoad.UserPath
	}
	return output.New(output.CodeWeChatAuth, "missing wechat app_id or app_secret").
		WithDetails(map[string]any{
			"config_path": configPath,
			"env":         []string{"WECHAT_APP_ID", "WECHAT_APP_SECRET", "WECHAT_ACCESS_TOKEN"},
			"hint":        "Set WECHAT_APP_ID and WECHAT_APP_SECRET, or configure wechat.app_id and wechat.app_secret.",
		})
}

// mapWeChatError 把 core 层的 wechat 错误类型映射到统一错误码。
func mapWeChatError(err error) *output.AppError {
	var authErr *wechat.AuthError
	var netErr *wechat.NetworkError
	var fileErr *wechat.FileError
	var apiErr *wechat.APIError

	switch {
	case errors.As(err, &authErr):
		return output.New(output.CodeWeChatAuth, err.Error())
	case errors.As(err, &netErr):
		return output.New(output.CodeNetworkError, err.Error())
	case errors.As(err, &fileErr):
		return output.Newf(output.CodeFileNotFound, "%s", err.Error())
	case errors.As(err, &apiErr):
		ae := output.New(output.CodeWeChatAPI, err.Error())
		if hint := apiErr.Hint(); hint != "" {
			ae = ae.WithDetails(map[string]any{
				"errcode": apiErr.ErrCode,
				"errmsg":  apiErr.ErrMsg,
				"hint":    hint,
			})
		}
		return ae
	default:
		return output.Wrap(err, output.CodeInternalError)
	}
}

// firstNonEmpty 返回第一个非空（去空白后非空）字符串。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
