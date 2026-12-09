// Package codex manages local Codex account settings and the ZenMux model catalog.
package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

type setting struct {
	key   string
	value any
}

var providerSettings = []setting{
	{"name", "ZenMux"}, {"base_url", "https://zenmux.ai/api/v1"},
	{"env_key", "ZENMUX_API_KEY"}, {"wire_api", "responses"},
}

// Additional settings from refresh-codex-models.mjs. They change global Codex
// permissions/limits, not authentication, so require an explicit opt-in.
var fullAccessPreset = []setting{
	{"approval_policy", "never"}, {"sandbox_mode", "danger-full-access"}, {"approvals_reviewer", "user"},
	{"model_reasoning_effort", "high"}, {"model_context_window", 1050000}, {"model_auto_compact_token_limit", 900000},
}

// Edit complete TOML expressions, not lines matching a regex (a profile,
// multiline instructions, or commented-out table may contain the same keys).
func accountConfig(src []byte, account, catalogPath string, fullAccess bool) ([]byte, error) {
	var current map[string]any
	if err := toml.Unmarshal(src, &current); err != nil {
		return nil, errors.New("invalid Codex TOML; the original file was not modified")
	}
	var rootSettings []setting
	remove := map[string]bool{}
	if account == "zenmux" {
		rootSettings = []setting{{"model_provider", account}, {"model_catalog_json", catalogPath}}
		if fullAccess {
			rootSettings = append(rootSettings, fullAccessPreset...)
		}
		for _, s := range rootSettings {
			remove[s.key] = true
		}
	} else {
		if v := current["model_provider"]; v != nil && v != "zenmux" && v != "openai" {
			return nil, errors.New("another provider is selected; check config.toml before restoring authentication")
		}
		remove["model_provider"] = current["model_provider"] == "zenmux"
		if v, ok := current["model_catalog_json"].(string); ok {
			p, err := absolutePath(v)
			remove["model_catalog_json"] = err == nil && p == filepath.Clean(catalogPath)
		}
	}
	eol := "\n"
	if bytes.Contains(src, []byte("\r\n")) {
		eol = "\r\n"
	}
	var out bytes.Buffer
	writeSettings := func(settings []setting) {
		for _, s := range settings {
			val, _ := json.Marshal(s.value)
			out.WriteString(s.key + " = ")
			out.Write(val)
			out.WriteString(eol)
		}
	}
	writeSettings(rootSettings)
	pos := 0
	lineEnd := func(i int) int {
		if n := bytes.IndexByte(src[i:], '\n'); n >= 0 {
			return i + n + 1
		}
		return len(src)
	}
	newline := func() {
		if b := out.Bytes(); len(b) > 0 && b[len(b)-1] != '\n' {
			out.WriteString(eol)
		}
	}
	var p unstable.Parser
	p.Reset(src)
	root, provider, seen := true, false, false
	for p.NextExpression() {
		n := p.Expression()
		keys := n.Key()
		var names []string
		for keys.Next() {
			names = append(names, string(keys.Node().Data))
		}
		if n.Kind != unstable.KeyValue {
			root = false
			provider = account == "zenmux" && n.Kind == unstable.Table && slices.Equal(names, []string{"model_providers", "zenmux"})
			if provider {
				seen = true
				end := lineEnd(int(n.Child().Raw.Offset))
				out.Write(src[pos:end])
				pos = end
				newline()
				writeSettings(providerSettings)
			}
			continue
		}
		if len(names) != 1 {
			continue
		}
		if root && remove[names[0]] || provider && slices.ContainsFunc(providerSettings, func(s setting) bool { return s.key == names[0] }) {
			start := int(n.Raw.Offset)
			start = bytes.LastIndexByte(src[:start], '\n') + 1
			out.Write(src[pos:start])
			pos = lineEnd(int(n.Raw.Offset + n.Raw.Length))
		}
	}
	if p.Error() != nil {
		return nil, errors.New("could not locate Codex configuration fields safely")
	}
	out.Write(src[pos:])
	if account == "zenmux" && !seen {
		newline()
		out.WriteString("[model_providers.zenmux]" + eol)
		writeSettings(providerSettings)
	}
	// Inline tables and dotted definitions can conflict with a new table.
	// Fail closed, without including a parser diagnostic (it may echo a key).
	var check map[string]any
	if err := toml.Unmarshal(out.Bytes(), &check); err != nil {
		return nil, errors.New("could not merge Codex configuration safely; use a separate [model_providers.zenmux] table")
	}
	// nil is reserved for a missing file during rollback; an empty config is a file.
	if out.Len() == 0 {
		return []byte{}, nil
	}
	return out.Bytes(), nil
}

func absolutePath(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
	}
	return filepath.Abs(p)
}
