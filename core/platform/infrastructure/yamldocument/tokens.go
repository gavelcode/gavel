package yamldocument

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/platform/domain/tokentext"
)

func RefuseTokens(data []byte, mayHold ...string) error {
	var document yaml.Node
	readable := yaml.Unmarshal(data, &document) == nil
	allowed := map[int]bool{}
	for _, path := range mayHold {
		if line := lineOf(&document, strings.Split(path, ".")); readable && line > 0 {
			allowed[line] = true
		}
	}
	for index, text := range strings.Split(string(data), "\n") {
		line := index + 1
		unreadableButLikely := !readable && len(mayHold) > 0 && strings.HasPrefix(strings.TrimSpace(text), "token:")
		if !allowed[line] && !unreadableButLikely && tokentext.Text(text).Has() {
			return tokenWritten(line)
		}
	}
	if readable {
		if line := decodedTokenLine(&document, allowed); line > 0 {
			return tokenWritten(line)
		}
	}
	return nil
}

func tokenWritten(line int) error {
	return fmt.Errorf("line %d: a Gavel token is written there: a token goes only in server.token, or better in GAVEL_TOKEN, and it must be revoked if the file was committed", line)
}

func decodedTokenLine(node *yaml.Node, allowed map[int]bool) int {
	if node.Kind == yaml.ScalarNode && !allowed[node.Line] && tokentext.Text(node.Value).Has() {
		return node.Line
	}
	for _, child := range node.Content {
		if line := decodedTokenLine(child, allowed); line > 0 {
			return line
		}
	}
	return 0
}

func lineOf(node *yaml.Node, path []string) int {
	if node.Kind == yaml.DocumentNode && len(node.Content) == 1 {
		return lineOf(node.Content[0], path)
	}
	if len(path) == 0 {
		return node.Line
	}
	if node.Kind != yaml.MappingNode {
		return 0
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		if node.Content[index].Value == path[0] {
			return lineOf(node.Content[index+1], path[1:])
		}
	}
	return 0
}
