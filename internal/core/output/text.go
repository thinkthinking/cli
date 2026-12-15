package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"
)

// Text is a presentation of the same data as JSON. Never send diagnostics to stdout.
type textWriter struct {
	out, diagnostic io.Writer
	command         string
	style, errors   palette
}

func NewTextWriter(out, diagnostic io.Writer, command string) OutputWriter {
	return &textWriter{out: out, diagnostic: diagnostic, command: command}
}

// NewTerminalWriter is opt-in: a captured workspace result must always be
// plain, and a terminal stdout does not imply that stderr is a terminal too.
func NewTerminalWriter(out, diagnostic io.Writer, command string, diagnosticTTY bool) OutputWriter {
	return &textWriter{out: out, diagnostic: diagnostic, command: command, style: true, errors: palette(diagnosticTTY)}
}

type palette bool

const (
	mint  = "68;211;180"
	iris  = "145;148;235"
	gray  = "131;147;169"
	coral = "234;130;117"
)

func (p palette) paint(rgb, s string) string {
	if !p || s == "" {
		return s
	}
	return "\x1b[38;2;" + rgb + "m" + s + "\x1b[0m"
}

// Progress writes a permanent, single-line milestone, not a spinner or a
// cursor update. The caller opts in only on an interactive diagnostic stream.
func Progress(w io.Writer, color bool, label, text string) {
	fmt.Fprintln(w, palette(color).paint(iris, Printable(label)), Printable(text))
}

// Printable prevents terminal control sequences in filenames, metadata or remote errors.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) {
			return ' '
		}
		return r
	}, s)
}

func (w *textWriter) Error(e *AppError) error {
	if e == nil {
		e = New(CodeInternalError, "unknown error")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", w.errors.paint(coral, "Error ["+Printable(e.Code)+"]:"), Printable(e.Message))
	w.errors.fields(&b, e.Details, "  ")
	_, err := io.WriteString(w.diagnostic, b.String())
	return err
}
func (w *textWriter) Success(value any) error {
	// Use the JSON tags on service result types; this view cannot expose private fields.
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var m map[string]any
	if err = dec.Decode(&m); err != nil {
		return err
	}
	var b strings.Builder
	p := w.style
	success := func(title string) { fmt.Fprintln(&b, p.paint(mint, "✓ "+title)) }
	switch w.command {
	case "version":
		p = false
		fmt.Fprintf(&b, "%s %s\n", Printable(fmt.Sprint(m["name"])), Printable(fmt.Sprint(m["version"])))
		delete(m, "name")
		delete(m, "version")
	case "convert":
		success("Converted Markdown")
		_, inline := m["html"]
		delete(m, "html")
		delete(m, "html_path")
		if inline && m["preview_path"] == nil && m["copied"] == nil {
			m["hint"] = "Use -o <file> to save HTML, --preview to open it, or --json for data.html."
		}
	case "draft":
		success("Draft created in WeChat")
		delete(m, "created")
	case "get":
		fmt.Fprintf(&b, "%s: ", p.paint(iris, Printable(fmt.Sprint(m["key"]))))
		p.renderValue(&b, m["value"], "  ")
		m = nil
	case "path":
		fmt.Fprintln(&b, p.paint(iris, "Configuration paths"))
	case "set":
		success("Configuration updated")
		delete(m, "updated")
	case "list":
		fmt.Fprintln(&b, p.paint(iris, "Configuration"))
	case "init":
		if m["created"] == true {
			success("Configuration created")
		} else {
			fmt.Fprintln(&b, p.paint(coral, "Configuration already exists"))
		}
		delete(m, "created_files")
		delete(m, "created")
	case "switch", "refresh":
		success("Codex operation complete")
	case "claude":
		success("Claude Code operation complete")
		m["hint"] = "Restart Claude Code 2.1.242+ and open /model."
	case "claude-status":
		fmt.Fprintln(&b, p.paint(iris, "Claude Code status · local configuration"))
	case "claude-models", "codex-models", "dsh-models":
		client := map[string]string{"claude-models": "Claude Code", "codex-models": "Codex", "dsh-models": "DeepSeek Harness"}[w.command]
		models, _ := m["models"].([]any)
		fmt.Fprintf(&b, "%s · %d\n", p.paint(iris, "ZenMux models for "+client), len(models))
		for _, entry := range models {
			row, _ := entry.(map[string]any)
			id := Printable(fmt.Sprint(row["id"]))
			name := Printable(fmt.Sprint(row["display_name"]))
			fmt.Fprint(&b, "  "+p.paint(mint, id))
			if name != id {
				fmt.Fprint(&b, "  "+name)
			}
			b.WriteByte('\n')
		}
		m = nil
	case "dsh":
		success("DeepSeek Harness operation complete")
	case "codex-status":
		fmt.Fprintln(&b, p.paint(iris, "Codex status · local configuration"))
	case "dsh-status":
		fmt.Fprintln(&b, p.paint(iris, "DeepSeek Harness status · local configuration"))
	case "doctor":
		fmt.Fprintf(&b, "%s · %s %s · %v warning(s)\n", p.paint(iris, "Diagnostics"), Printable(fmt.Sprint(m["platform"])), Printable(fmt.Sprint(m["version"])), m["warnings"])
		checks, _ := m["checks"].([]any)
		for _, raw := range checks {
			check, _ := raw.(map[string]any)
			kind, color := "·", gray
			switch check["status"] {
			case "ok":
				kind, color = "✓", mint
			case "warning":
				kind, color = "!", coral
			}
			fmt.Fprintf(&b, "  %s %-15s %s", p.paint(color, kind), Printable(fmt.Sprint(check["name"])), Printable(fmt.Sprint(check["message"])))
			if check["version"] != nil {
				fmt.Fprintf(&b, " (%s)", Printable(fmt.Sprint(check["version"])))
			}
			if check["path"] != nil {
				fmt.Fprintf(&b, " · %s", Printable(fmt.Sprint(check["path"])))
			}
			b.WriteByte('\n')
		}
		m = map[string]any{"path_entries": m["path_entries"], "loaded_config_files": m["loaded_config_files"]}
	case "uninstall":
		if m["status"] == "uninstalled" {
			success("Uninstalled thinkthinking · kept configuration and skills")
		} else {
			fmt.Fprintln(&b, p.paint(iris, "Uninstall · no files removed"))
		}
		delete(m, "status")
	case "skills-installed":
		fmt.Fprintln(&b, p.paint(iris, "Installed skills"))
		scopes, _ := m["scopes"].([]any)
		for _, raw := range scopes {
			scope, _ := raw.(map[string]any)
			skills, _ := scope["skills"].([]any)
			fmt.Fprintf(&b, "  %s · %d · %s\n", p.paint(iris, Printable(fmt.Sprint(scope["scope"]))), len(skills), Printable(fmt.Sprint(scope["path"])))
			for _, raw := range skills {
				skill, _ := raw.(map[string]any)
				metadata := "untracked"
				if skill["tracked"] == true {
					metadata = "tracked"
				}
				fmt.Fprintf(&b, "    %-28s %s · Claude Code: %s\n", Printable(fmt.Sprint(skill["name"])), metadata, Printable(fmt.Sprint(skill["claude_state"])))
			}
		}
		m = nil
	case "skills-update", "skills-remove":
		switch m["status"] {
		case "preview":
			fmt.Fprintln(&b, p.paint(iris, "Skill maintenance preview · no files changed"))
		case "refreshed":
			success("Skills refreshed from their recorded sources")
		case "removed":
			success("Skills removed")
		}
		delete(m, "status")
	case "upgrade":
		current := Printable(fmt.Sprint(m["current_version"]))
		latest := Printable(fmt.Sprint(m["latest_version"]))
		switch m["status"] {
		case "upgraded":
			success(fmt.Sprintf("Upgraded thinkthinking %s → %s", current, latest))
		case "update_available":
			fmt.Fprintf(&b, "Update available: %s → %s\n", current, latest)
		case "up_to_date":
			success("thinkthinking is up to date · " + current)
		case "newer_than_latest":
			fmt.Fprintf(&b, "thinkthinking %s is newer than the latest stable release (%s)\n", current, latest)
		}
		delete(m, "status")
		delete(m, "current_version")
		delete(m, "latest_version")
	case "skills":
		if groups, ok := m["groups"].([]any); ok {
			p.skillsList(&b, groups, m["origin"])
			m = nil
		} else {
			names, _ := m["installed"].([]any)
			success(fmt.Sprintf("Skills installed · %d", len(names)))
		}
	}
	p.fields(&b, m, "  ")
	_, err = io.WriteString(w.out, b.String())
	return err
}

// Keep catalog order and show the install name, source and bundle marker on
// one line. The full source URL remains available in the JSON envelope.
func (p palette) skillsList(b *strings.Builder, groups []any, origin any) {
	count, width := 0, 0
	for _, raw := range groups {
		group, _ := raw.(map[string]any)
		entries, _ := group["skills"].([]any)
		count += len(entries)
		for _, row := range entries {
			e, _ := row.(map[string]any)
			name, _ := e["name"].(string)
			width = max(width, min(len(name), 28))
		}
	}
	fmt.Fprintf(b, "%s  %s\n", p.paint(mint, "Skills"), p.paint(gray, fmt.Sprintf("%d · %s", count, Printable(fmt.Sprint(origin)))))
	for _, raw := range groups {
		group, _ := raw.(map[string]any)
		entries, _ := group["skills"].([]any)
		fmt.Fprintln(b, "  "+p.paint(iris, Printable(fmt.Sprint(group["name"]))))
		for _, row := range entries {
			e, _ := row.(map[string]any)
			name := Printable(fmt.Sprint(e["name"]))
			source := strings.TrimPrefix(Printable(fmt.Sprint(e["source"])), "https://github.com/")
			fmt.Fprintf(b, "    %-*s  %s", width, name, p.paint(gray, source))
			if e["bundle"] == true {
				b.WriteString(p.paint(mint, "  [bundle]"))
			}
			b.WriteByte('\n')
		}
	}
}

func (p palette) fields(b *strings.Builder, m map[string]any, indent string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Put the outcome before metadata and actionable hints at the end.
	priority := func(k string) int {
		switch k {
		case "title", "provider", "key", "path", "selectable", "output_file":
			return 0
		case "warnings", "note", "hint", "failed":
			return 2
		}
		return 1
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := priority(keys[i]), priority(keys[j])
		return a < b || (a == b && keys[i] < keys[j])
	})
	for _, k := range keys {
		if k == "warnings" {
			warnings, _ := m[k].([]any)
			for _, warning := range warnings {
				fmt.Fprintln(b, indent+p.paint(coral, "! Warning:"), Printable(fmt.Sprint(warning)))
			}
			continue
		}
		label := strings.ReplaceAll(Printable(k), "_", " ")
		color := gray
		switch k {
		case "failed", "duplicates_skipped", "note":
			color = coral
		case "title", "output", "preview_path", "media_id", "provider", "model_count", "selectable", "config_file", "output_file", "path", "key", "hint", "installed":
			color = iris
		}
		if _, nested := m[k].(map[string]any); nested {
			color = iris
		}
		fmt.Fprintf(b, "%s%s ", indent, p.paint(color, label+":"))
		p.renderValue(b, m[k], indent+"  ")
	}
}
func (p palette) renderValue(b *strings.Builder, v any, indent string) {
	switch x := v.(type) {
	case nil:
		b.WriteString("—\n")
	case map[string]any:
		b.WriteByte('\n')
		p.fields(b, x, indent)
	case []string: // AppError.Details is not JSON-decoded.
		if len(x) == 0 {
			b.WriteString("none\n")
			return
		}
		b.WriteByte('\n')
		for _, s := range x {
			fmt.Fprintln(b, indent+"• "+Printable(s))
		}
	case []any:
		if len(x) == 0 {
			b.WriteString("none\n")
			return
		}
		b.WriteByte('\n')
		for _, a := range x {
			b.WriteString(indent + "• ")
			p.renderValue(b, a, indent+"  ")
		}
	default:
		fmt.Fprintln(b, Printable(fmt.Sprint(v)))
	}
}
