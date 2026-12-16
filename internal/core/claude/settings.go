package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/thinkthinking/cli/internal/core/zenmux"
)

const baseKey = "ANTHROPIC_BASE_URL"

var gatewayEnvDefaults = map[string]string{
	"CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS":   "1",
	"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
	"CLAUDE_CODE_ATTRIBUTION_HEADER":           "0",
}

// Claude Code does not interpolate ${...} in settings.env. Resolve the key
// at runtime, and only when the configured gateway is still ZenMux.
func keyHelper() string {
	if runtime.GOOS == "windows" {
		return `powershell.exe -NoProfile -NonInteractive -Command "if ($env:ANTHROPIC_BASE_URL -ceq '` + zenmux.AnthropicBaseURL + `' -and $env:ZENMUX_API_KEY) { [Console]::Write($env:ZENMUX_API_KEY) } else { exit 1 }"`
	}
	return `[ "$ANTHROPIC_BASE_URL" = "` + zenmux.AnthropicBaseURL + `" ] && [ -n "$ZENMUX_API_KEY" ] && printf '%s' "$ZENMUX_API_KEY"`
}

type object = map[string]any

type settings struct {
	root, env, picker object
	options           []any
}

func parseSettings(data []byte) (*settings, error) {
	s := &settings{root: object{}, env: object{}, picker: object{}}
	if data == nil {
		return s, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if !utf8.Valid(data) || !json.Valid(data) || dec.Decode(&s.root) != nil || s.root == nil {
		return nil, errors.New("expected a JSON object in Claude Code settings")
	}
	if v, ok := s.root["env"]; ok {
		if s.env, ok = v.(object); !ok {
			return nil, errors.New("expected a Claude Code env object")
		}
		for _, value := range s.env {
			if _, ok := value.(string); !ok {
				return nil, errors.New("expected strings in Claude Code env")
			}
		}
	}
	if v, ok := s.root["modelPicker"]; ok {
		if s.picker, ok = v.(object); !ok {
			return nil, errors.New("expected a Claude Code modelPicker object")
		}
		if s.options, ok = s.picker["options"].([]any); !ok {
			return nil, errors.New("expected an array in modelPicker.options")
		}
		for _, raw := range s.options {
			row, _ := raw.(object)
			id, _ := row["model"].(string)
			if strings.TrimSpace(id) == "" {
				return nil, errors.New("invalid Claude Code modelPicker option")
			}
		}
	}
	return s, nil
}

func (s *settings) configured() bool {
	base, ok := s.env[baseKey].(string)
	if !ok {
		base = os.Getenv(baseKey)
	}
	return strings.TrimSuffix(base, "/") == zenmux.AnthropicBaseURL
}

func (s *settings) configure() error {
	// Do not send a previously configured provider's credentials to ZenMux.
	if helper, ok := s.root["apiKeyHelper"]; ok && helper != keyHelper() {
		return errors.New("refusing to replace an existing apiKeyHelper; configure ZenMux separately and use claude refresh")
	}
	if _, ok := s.root["customHeadersHelper"]; ok && !s.configured() {
		return errors.New("refusing to redirect a customHeadersHelper to ZenMux")
	}
	base, _ := s.env[baseKey].(string)
	token, _ := s.env["ANTHROPIC_AUTH_TOKEN"].(string)
	apiKey, _ := s.env["ANTHROPIC_API_KEY"].(string)
	headers, _ := s.env["ANTHROPIC_CUSTOM_HEADERS"].(string)
	if (token != "" || apiKey != "" || headers != "") && strings.TrimSuffix(base, "/") != zenmux.AnthropicBaseURL {
		return errors.New("refusing to redirect existing Claude Code credentials; remove conflicting provider settings first")
	}
	if headers == "" && os.Getenv("ANTHROPIC_CUSTOM_HEADERS") != "" && !s.configured() {
		return errors.New("unset ANTHROPIC_CUSTOM_HEADERS before switching to ZenMux")
	}
	s.env[baseKey] = zenmux.AnthropicBaseURL
	s.root["env"] = s.env
	// Shell credentials take precedence over the helper. Mask them without
	// modifying the shell profile or copying a key into the file.
	s.env["ANTHROPIC_AUTH_TOKEN"] = token
	s.env["ANTHROPIC_API_KEY"] = apiKey
	// Disable Anthropic-specific experimental betas, nonessential traffic, and
	// attribution headers by default for multi-model ZenMux routing, while
	// preserving explicit user overrides in settings.json.
	for k, v := range gatewayEnvDefaults {
		if _, ok := s.env[k]; !ok {
			s.env[k] = v
		}
	}
	if token == "" && apiKey == "" {
		s.root["apiKeyHelper"] = keyHelper()
	}
	return nil
}

// Distinguish our rows by their visible attribution, without adding private
// schema keys to settings.json. Keep manually configured rows and metadata.
func (s *settings) render(models []zenmux.AnthropicModel) ([]byte, error) {
	manual := make(map[string]bool)
	var rows []any
	for _, raw := range s.options {
		row := raw.(object)
		id := row["model"].(string)
		if row["description"] != "ZenMux · "+id {
			manual[id] = true
			rows = append(rows, row)
		}
	}
	for _, m := range models {
		if !manual[m.ID] {
			rows = append(rows, object{"model": m.ID, "label": m.Name, "description": "ZenMux · " + m.ID})
		}
	}
	if _, ok := s.picker["replaceBuiltInOptions"]; !ok {
		s.picker["replaceBuiltInOptions"] = true
	}
	s.picker["options"] = rows
	s.root["modelPicker"] = s.picker
	b, err := json.MarshalIndent(s.root, "", "  ")
	return append(b, '\n'), err
}
