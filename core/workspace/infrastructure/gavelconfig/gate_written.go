package gavelconfig

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

type writtenDocument struct {
	Projects []writtenProject `yaml:"projects"`
}

type writtenProject struct {
	Gate yaml.Node `yaml:"quality_gate"`
}

func noteWrittenGates(data []byte, dto *configDTO) error {
	var written writtenDocument
	if err := yaml.Unmarshal(data, &written); err != nil {
		return fmt.Errorf("read the written quality gates: %w", err)
	}
	for index := range dto.Projects {
		if index >= len(written.Projects) {
			break
		}
		gate := resolveAlias(&written.Projects[index].Gate)
		if gate.Kind == 0 {
			continue
		}
		dto.Projects[index].GateWritten = true
		if gate.Kind != yaml.MappingNode {
			continue
		}
		for _, section := range effectiveEntries(gate) {
			if resolveAlias(section.value).Tag == "!!null" {
				dto.Projects[index].Gate.writeEmpty(section.key)
			}
		}
	}
	return nil
}

type entry struct {
	key   string
	value *yaml.Node
}

const mergeKeyTag = "!!merge"

func resolveAlias(node *yaml.Node) *yaml.Node {
	for node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}
	return node
}

func effectiveEntries(mapping *yaml.Node) []entry {
	var entries []entry
	seen := map[string]bool{}
	add := func(candidates []entry) {
		for _, candidate := range candidates {
			if !seen[candidate.key] {
				seen[candidate.key] = true
				entries = append(entries, candidate)
			}
		}
	}
	var merged []*yaml.Node
	var own []entry
	for position := 0; position+1 < len(mapping.Content); position += 2 {
		key, value := mapping.Content[position], mapping.Content[position+1]
		if key.Tag == mergeKeyTag {
			merged = append(merged, mergedMappings(value)...)
			continue
		}
		own = append(own, entry{key: key.Value, value: value})
	}
	add(own)
	for _, source := range merged {
		add(effectiveEntries(source))
	}
	return entries
}

func mergedMappings(value *yaml.Node) []*yaml.Node {
	value = resolveAlias(value)
	switch value.Kind {
	case yaml.MappingNode:
		return []*yaml.Node{value}
	case yaml.SequenceNode:
		var sources []*yaml.Node
		for _, item := range value.Content {
			if resolved := resolveAlias(item); resolved.Kind == yaml.MappingNode {
				sources = append(sources, resolved)
			}
		}
		return sources
	}
	return nil
}
