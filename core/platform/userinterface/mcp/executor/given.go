package executor

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

type Given struct {
	empty []string
}

func (g *Given) Read(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("the inputs are not an object: %w", err)
	}
	g.empty = nil
	for name, value := range raw {
		var text string
		if json.Unmarshal(value, &text) == nil && strings.TrimSpace(text) == "" {
			g.empty = append(g.empty, name)
		}
	}
	sort.Strings(g.empty)
	return nil
}

func (g Given) Refusal() string {
	return g.RefusalOf(g.empty...)
}

func (g Given) RefusalOf(names ...string) string {
	for _, empty := range g.empty {
		if slices.Contains(names, empty) {
			return fmt.Sprintf("'%s' is empty: omit it to mean the default, or say what it is", empty)
		}
	}
	return ""
}
