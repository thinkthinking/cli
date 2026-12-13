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
}

func NewTextWriter(out, diagnostic io.Writer, command string) OutputWriter {
	return &textWriter{out, diagnostic, command}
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
	fmt.Fprintf(&b, "Error [%s]: %s\n", Printable(e.Code), Printable(e.Message))
	fields(&b, e.Details, "  ")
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
	switch w.command {
	case "version":
		fmt.Fprintf(&b, "%s %s\n", Printable(fmt.Sprint(m["name"])), Printable(fmt.Sprint(m["version"])))
		delete(m, "name")
		delete(m, "version")
	case "convert":
		b.WriteString("Converted Markdown\n")
		_, inline := m["html"]
		delete(m, "html")
		delete(m, "html_path")
		if inline && m["preview_path"] == nil && m["copied"] == nil {
			b.WriteString("  Use -o <file> to save HTML, --preview to open it, or --json for data.html.\n")
		}
	case "draft", "post":
		b.WriteString("Draft created in WeChat\n")
		delete(m, "created")
	case "get":
		fmt.Fprintf(&b, "%s: ", Printable(fmt.Sprint(m["key"])))
		renderValue(&b, m["value"], "  ")
		m = nil
	case "set":
		b.WriteString("Configuration updated\n")
		delete(m, "updated")
	case "list":
		b.WriteString("Configuration\n")
	case "init":
		if m["created"] == true {
			b.WriteString("Configuration created\n")
		} else {
			b.WriteString("Configuration already exists\n")
		}
		delete(m, "created_files")
		delete(m, "created")
	case "switch", "refresh", "dsh":
		if m["dry_run"] == true {
			b.WriteString("Preview · no live files changed\n")
		} else if w.command == "dsh" {
			b.WriteString("DeepSeek Harness operation complete\n")
		} else {
			b.WriteString("Codex operation complete\n")
		}
	}
	fields(&b, m, "  ")
	_, err = io.WriteString(w.out, b.String())
	return err
}
func fields(b *strings.Builder, m map[string]any, indent string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "warnings" && m[k] == nil {
			continue
		}
		label := strings.ReplaceAll(Printable(k), "_", " ")
		fmt.Fprintf(b, "%s%s: ", indent, label)
		renderValue(b, m[k], indent+"  ")
	}
}
func renderValue(b *strings.Builder, v any, indent string) {
	switch x := v.(type) {
	case nil:
		b.WriteString("—\n")
	case map[string]any:
		b.WriteByte('\n')
		fields(b, x, indent)
	case []any:
		if len(x) == 0 {
			b.WriteString("none\n")
			return
		}
		b.WriteByte('\n')
		for _, a := range x {
			b.WriteString(indent + "• ")
			renderValue(b, a, indent+"  ")
		}
	default:
		fmt.Fprintln(b, Printable(fmt.Sprint(v)))
	}
}
