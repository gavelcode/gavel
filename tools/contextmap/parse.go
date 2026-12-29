package contextmap

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

type entry struct {
	key   string
	node  *yaml.Node
	value *yaml.Node
}

type mapReader struct {
	problems []string
}

func (reader *mapReader) fail(node *yaml.Node, format string, args ...any) {
	reader.problems = append(reader.problems, fmt.Sprintf("%s:%d: %s", MapPath, node.Line, fmt.Sprintf(format, args...)))
}

func (reader *mapReader) entries(node *yaml.Node, what string) []entry {
	if node.Kind != yaml.MappingNode {
		reader.fail(node, "%s must be a mapping", what)
		return nil
	}
	seen := map[string]bool{}
	out := make([]entry, 0, len(node.Content)/pairWidth)
	for index := 0; index+1 < len(node.Content); index += pairWidth {
		key := node.Content[index]
		if seen[key.Value] {
			reader.fail(key, "key %q twice in %s", key.Value, what)
			continue
		}
		seen[key.Value] = true
		out = append(out, entry{key: key.Value, node: key, value: node.Content[index+1]})
	}
	return out
}

func (reader *mapReader) text(field entry, what string) string {
	if field.value.Kind != yaml.ScalarNode {
		reader.fail(field.value, "%s must be text", what)
		return ""
	}
	return strings.TrimSpace(field.value.Value)
}

func (reader *mapReader) names(field entry, what string) []string {
	if field.value.Kind != yaml.SequenceNode {
		reader.fail(field.value, "%s must be a list of names", what)
		return nil
	}
	out := make([]string, 0, len(field.value.Content))
	for _, item := range field.value.Content {
		if item.Kind != yaml.ScalarNode {
			reader.fail(item, "%s must be a list of names", what)
			continue
		}
		out = append(out, item.Value)
	}
	return out
}

func (reader *mapReader) words(field entry, owner string) []Word {
	entries := reader.entries(field.value, fmt.Sprintf("words of context %q", owner))
	out := make([]Word, 0, len(entries))
	for _, word := range entries {
		out = append(out, Word{Name: word.key, Meaning: reader.text(word, "word "+word.key)})
	}
	return out
}

func (reader *mapReader) context(field entry) Context {
	ctx := Context{Name: field.key}
	where := fmt.Sprintf("context %q", field.key)
	for _, attribute := range reader.entries(field.value, where) {
		switch attribute.key {
		case "kind":
			ctx.Kind = reader.text(attribute, "kind")
		case "does":
			ctx.Does = reader.text(attribute, "does")
		case "words":
			ctx.Words = reader.words(attribute, field.key)
		case "shares":
			ctx.Shares = reader.names(attribute, "shares")
		case "asks":
			ctx.Asks = reader.names(attribute, "asks")
		default:
			reader.fail(attribute.node, "unknown key %q in %s", attribute.key, where)
		}
	}
	return ctx
}

func (reader *mapReader) reopen(field entry) []Reopen {
	entries := reader.entries(field.value, "reopen_when")
	out := make([]Reopen, 0, len(entries))
	for _, item := range entries {
		out = append(out, Reopen{Name: item.key, Text: reader.text(item, "reopen_when "+item.key)})
	}
	return out
}

func Parse(data []byte) (Map, []string) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Map{}, []string{fmt.Sprintf("%s is not valid YAML: %v", MapPath, err)}
	}
	if len(doc.Content) == 0 {
		return Map{}, []string{MapPath + " is empty"}
	}

	reader := &mapReader{}
	var parsed Map
	for _, top := range reader.entries(doc.Content[0], "the map") {
		switch top.key {
		case "contexts":
			for _, ctx := range reader.entries(top.value, "contexts") {
				parsed.Contexts = append(parsed.Contexts, reader.context(ctx))
			}
		case "reopen_when":
			parsed.Reopen = reader.reopen(top)
		default:
			reader.fail(top.node, "unknown key %q in the map", top.key)
		}
	}
	return parsed, reader.problems
}
