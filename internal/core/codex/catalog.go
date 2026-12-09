package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type capability struct {
	Slug       string   `json:"slug"`
	Protocols  []string `json:"protocols"`
	Parameters []string `json:"parameters"`
	Aliases    []string `json:"aliases"`
}

func tokens(s string) []string {
	out := []string{}
	for token := range strings.SplitSeq(s, ",") {
		if v := strings.TrimSpace(token); v != "" {
			out = append(out, v)
		}
	}
	return out
}

var flight = regexp.MustCompile(`(?s)self\.__next_f\.push\((\[.*?\])\)</script>`)

// The public Responses listing embeds its capability records as JSON inside
// Next.js Flight text frames. Join split frames and decode JSON, never JS.
func parseCapabilities(page []byte) (map[string]capability, error) {
	var text bytes.Buffer
	for _, m := range flight.FindAllSubmatch(page, -1) {
		var frame []json.RawMessage
		if json.Unmarshal(m[1], &frame) != nil {
			return nil, errors.New("unrecognized ZenMux capabilities page format")
		}
		if len(frame) < 2 || string(frame[0]) != "1" {
			continue
		}
		var s string
		if json.Unmarshal(frame[1], &s) == nil {
			text.WriteString(s)
		}
	}
	caps := map[string]capability{}
	data := text.Bytes()
	prefix := []byte(`"models":[`)
	for {
		i := bytes.Index(data, prefix)
		if i < 0 {
			break
		}
		data = data[i+len(prefix)-1:]
		dec := json.NewDecoder(bytes.NewReader(data))
		var rows []struct {
			Slug       string   `json:"slug"`
			Protocols  string   `json:"suitable_api"`
			Parameters string   `json:"supported_parameters"`
			Aliases    []string `json:"aliases"`
		}
		if err := dec.Decode(&rows); err != nil {
			return nil, errors.New("could not parse model entries on the ZenMux capabilities page")
		}
		for _, r := range rows {
			if r.Slug != "" && r.Protocols != "" {
				caps[r.Slug] = capability{r.Slug, tokens(r.Protocols), tokens(r.Parameters), r.Aliases}
			}
		}
		data = data[dec.InputOffset():]
	}
	if len(caps) == 0 {
		return nil, errors.New("ZenMux Responses catalog not found; the provider page may have changed")
	}
	return caps, nil
}

type nativeModel struct {
	Slug       string `json:"slug"`
	Display    string `json:"display_name"`
	Search     bool   `json:"supports_search_tool"`
	SearchType string `json:"web_search_tool_type"`
}
type apiModel struct {
	ID           string   `json:"id"`
	Display      string   `json:"display_name"`
	Input        []string `json:"input_modalities"`
	Output       []string `json:"output_modalities"`
	Context      int64    `json:"context_length"`
	Capabilities struct {
		Reasoning json.RawMessage `json:"reasoning"`
	} `json:"capabilities"`
}
type modelEntry struct {
	nativeModel
	Context    int64          `json:"context_window"`
	MaxContext int64          `json:"max_context_window"`
	Input      []string       `json:"input_modalities"`
	Levels     []level        `json:"supported_reasoning_levels"`
	Visibility string         `json:"visibility"`
	Base       string         `json:"base_instructions"`
	Tools      []string       `json:"experimental_supported_tools"`
	Shell      string         `json:"shell_type"`
	API        bool           `json:"supported_in_api"`
	Priority   int            `json:"priority"`
	Verbosity  bool           `json:"support_verbosity"`
	Truncation map[string]any `json:"truncation_policy"`
}
type level struct {
	Effort      string `json:"effort"`
	Description string `json:"description"`
}

var reasoningLevels = []level{{"low", "Low effort, favor speed"}, {"medium", "Medium effort, balance speed and depth"}, {"high", "High effort for complex tasks"}, {"xhigh", "Extra high effort for deeper reasoning"}, {"max", "Maximum effort, favor depth"}}
var validSlug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$`)

type catalog struct {
	Models []modelEntry `json:"models"`
}
type Counts struct {
	Total           int `json:"total"`
	Selectable      int `json:"selectable"`
	Entries         int `json:"entries"`
	Excluded        int `json:"excluded"`
	UnverifiedTools int `json:"unverified_tools"`
}

func buildCatalog(raw, bundled []byte, caps map[string]capability) (catalog, Counts, []string, error) {
	var api struct {
		Data []apiModel `json:"data"`
	}
	var local struct {
		Models []nativeModel `json:"models"`
	}
	var out catalog
	var counts Counts
	excluded := []string{}
	if json.Unmarshal(raw, &api) != nil || len(api.Data) == 0 || json.Unmarshal(bundled, &local) != nil || len(local.Models) == 0 {
		return out, counts, nil, errors.New("invalid or empty ZenMux API response or built-in Codex catalog")
	}
	native := map[string]nativeModel{}
	for _, m := range local.Models {
		native[m.Slug] = m
	}
	seen := map[string]bool{}
	counts.Total = len(api.Data)
	for _, r := range api.Data {
		if !validSlug.MatchString(r.ID) {
			return out, counts, nil, errors.New("invalid ZenMux model ID")
		}
		cap := caps[r.ID]
		if !slices.Contains(r.Input, "text") || !slices.Contains(r.Output, "text") || !slices.Contains(cap.Protocols, "responses") {
			excluded = append(excluded, r.ID)
			continue
		}
		if r.Context < 1024 || r.Context > 1<<53-1 {
			return out, counts, nil, fmt.Errorf("invalid context length for model %s", r.ID)
		}
		n, ok := native[r.ID]
		if !ok && strings.HasPrefix(r.ID, "openai/") {
			for _, alias := range cap.Aliases {
				if n, ok = native[alias]; ok {
					break
				}
			}
		}
		if !ok && !slices.Contains(cap.Parameters, "tools") {
			if len(cap.Parameters) > 0 {
				excluded = append(excluded, r.ID)
				continue
			}
			counts.UnverifiedTools++
		}
		if n.Slug == "" {
			n.Slug = r.ID
		}
		if n.Display == "" {
			n.Display = r.Display
		}
		if n.Display == "" {
			n.Display = r.ID
		}
		if n.SearchType == "" {
			n.SearchType = "text"
		}
		if seen[n.Slug] || seen[r.ID] {
			return out, counts, nil, fmt.Errorf("duplicate model catalog slug: %s", r.ID)
		}
		seen[n.Slug] = true
		seen[r.ID] = true
		m := modelEntry{nativeModel: n, Context: r.Context, MaxContext: r.Context, Levels: []level{}, Tools: []string{}, Shell: "shell_command", API: true, Visibility: "list", Truncation: map[string]any{"mode": "bytes", "limit": 10000}}
		for _, v := range r.Input {
			if v == "text" || v == "image" {
				m.Input = append(m.Input, v)
			}
		}
		if string(r.Capabilities.Reasoning) == "true" {
			m.Levels = reasoningLevels
		}
		out.Models = append(out.Models, m)
		counts.Selectable++
		if n.Slug != r.ID {
			m.Slug = r.ID
			m.Visibility = "hide"
			out.Models = append(out.Models, m)
		}
	}
	if counts.Selectable == 0 {
		return out, counts, nil, errors.New("no matching Responses text models; existing catalog preserved")
	}
	counts.Excluded = len(excluded)
	counts.Entries = len(out.Models)
	return out, counts, excluded, nil
}
