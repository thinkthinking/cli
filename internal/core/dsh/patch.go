package dsh

import (
	"bytes"
	"errors"
	"io"
	"slices"

	"gopkg.in/yaml.v3"
)

const pluginName = "@deepseek-ai/dsh-llm-pi-ai"

var (
	invalidPatch = errors.New("cannot safely merge cordis.patch.yml; check the YAML list, duplicate keys and llm-pi-ai settings")
	missingRoute = errors.New("ZenMux is not configured; run 'thinkthinking dsh switch zenmux' first")
)

type patch struct {
	source []byte
	root   *yaml.Node
	route  *yaml.Node
	block  *yaml.Node
}

// Work on the syntax tree, not map[string]any: Cordis patches can include
// comments, insert lists, and !!js expressions that must remain inert.
func decodePatch(src []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var doc yaml.Node
	if err := dec.Decode(&doc); err == io.EOF {
		return &yaml.Node{Kind: yaml.SequenceNode}, nil
	} else if err != nil || doc.Content[0].Kind != yaml.SequenceNode || dec.Decode(new(yaml.Node)) != io.EOF {
		return nil, invalidPatch
	}
	return doc.Content[0], nil
}

func field(n *yaml.Node, key string) *yaml.Node {
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// Retain the source position of the smallest existing block being replaced.
func block(n *yaml.Node, key string) *yaml.Node {
	for i := 0; i < len(n.Content); i += 2 {
		if k := n.Content[i]; k.Value == key && k.Line > 0 {
			return &yaml.Node{Kind: yaml.MappingNode, Content: n.Content[i : i+2]}
		}
	}
	return nil
}

func put(n *yaml.Node, key string, value *yaml.Node) {
	if old := field(n, key); old != nil {
		value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
		*old = *value
		return
	}
	// Keep connection settings above what may be thousands of model lines.
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == "models" {
			n.Content = slices.Insert(n.Content, i, str(key), value)
			return
		}
	}
	n.Content = append(n.Content, str(key), value)
}

func str(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func validMap(n *yaml.Node) bool {
	if n.Kind != yaml.MappingNode || n.ShortTag() != "!!map" || n.Anchor != "" {
		return false
	}
	seen := make(map[string]bool)
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		if key.ShortTag() != "!!str" || seen[key.Value] {
			return false
		}
		seen[key.Value] = true
	}
	return true
}

func parsePatch(src []byte, modelsOnly bool) (*patch, error) {
	root, err := decodePatch(src)
	if err != nil {
		return nil, err
	}
	root.Style &^= yaml.FlowStyle
	var entry *yaml.Node
	for _, row := range root.Content {
		if !validMap(row) {
			return nil, invalidPatch
		}
		id := field(row, "id")
		if id != nil && id.Value == "llm-pi-ai" {
			if entry != nil {
				return nil, invalidPatch
			}
			entry = row
		}
	}
	if entry == nil {
		if modelsOnly {
			return nil, missingRoute
		}
		entry = &yaml.Node{Kind: yaml.MappingNode}
		put(entry, "id", str("llm-pi-ai"))
		root.Content = append(root.Content, entry)
	}
	if name := field(entry, "name"); name != nil && name.Value != pluginName {
		return nil, invalidPatch
	} else if name == nil && !modelsOnly {
		put(entry, "name", str(pluginName))
	}
	p := &patch{source: src, root: root}
	route := entry
	for _, key := range []string{"config", "providers", "zenmux"} {
		route.Style &^= yaml.FlowStyle
		if key == "zenmux" {
			p.block = block(route, key)
		}
		next := field(route, key)
		if next == nil {
			if modelsOnly {
				return nil, missingRoute
			}
			next = &yaml.Node{Kind: yaml.MappingNode}
			put(route, key, next)
		} else if !validMap(next) {
			return nil, invalidPatch
		}
		route = next
	}
	p.route = route
	route.Style &^= yaml.FlowStyle
	if modelsOnly {
		p.block = block(route, "models")
	} else {
		put(route, "displayName", str("ZenMux"))
		put(route, "apiKeyEnv", str("ZENMUX_API_KEY"))
		put(route, "api", str("anthropic-messages"))
		put(route, "baseURL", str(baseURL))
	}
	return p, nil
}

func (p *patch) render(models []model) ([]byte, error) {
	var list yaml.Node
	if err := list.Encode(models); err != nil {
		return nil, err
	}
	put(p.route, "models", &list)
	if p.block != nil {
		if data := p.replaceBlock(); data != nil {
			return data, nil
		}
	}
	// New entries and inline mappings may have no standalone block to swap.
	var out bytes.Buffer
	if p.root.Line == 0 && len(p.source) > 0 {
		// The decoder has no node to attach a comment-only file's header to.
		out.Write(bytes.ReplaceAll(bytes.TrimRight(p.source, "\r\n"), []byte("\r\n"), []byte("\n")))
		out.WriteByte('\n')
	}
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(p.root); err != nil {
		return nil, invalidPatch
	}
	data := out.Bytes()
	if bytes.Contains(p.source, []byte("\r\n")) {
		data = bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	}
	check, err := decodePatch(data)
	if err != nil || !sameYAML(check, p.root) {
		return nil, invalidPatch
	}
	return data, nil
}

// Keep unrelated formatting byte-for-byte for ordinary block-style patches.
// The parsed tree is authoritative: never accept a guessed boundary if it
// would change anything beyond the intended edit.
func (p *patch) replaceBlock() []byte {
	key := *p.block.Content[0]
	key.HeadComment, key.FootComment = "", ""
	lines := bytes.SplitAfter(p.source, []byte("\n"))
	start := key.Line - 1
	indent := bytes.Repeat([]byte(" "), key.Column-1)
	if start >= len(lines) || !bytes.HasPrefix(lines[start], indent) {
		return nil
	}
	end := start + 1
	for i := end; i < len(lines); i++ {
		line := bytes.TrimSpace(lines[i])
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		if !bytes.HasPrefix(lines[i], indent) || lines[i][len(indent)] != ' ' {
			break
		}
		end = i + 1
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if enc.Encode(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{&key, p.block.Content[1]}}) != nil {
		return nil
	}
	var out bytes.Buffer
	out.Write(bytes.Join(lines[:start], nil))
	for line := range bytes.Lines(buf.Bytes()) {
		out.Write(indent)
		out.Write(bytes.TrimSuffix(line, []byte("\n")))
		if bytes.HasSuffix(lines[start], []byte("\r\n")) {
			out.WriteByte('\r')
		}
		out.WriteByte('\n')
	}
	out.Write(bytes.Join(lines[end:], nil))
	check, err := decodePatch(out.Bytes())
	if err != nil || !sameYAML(check, p.root) {
		return nil
	}
	return out.Bytes()
}

// Validate the entire round trip, including scalar types and custom tags.
func sameYAML(a, b *yaml.Node) bool {
	if a.Kind != b.Kind || a.ShortTag() != b.ShortTag() || a.Value != b.Value || a.Anchor != b.Anchor || len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !sameYAML(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}
