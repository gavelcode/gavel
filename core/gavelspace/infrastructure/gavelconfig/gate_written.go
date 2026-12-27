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
		gate := &written.Projects[index].Gate
		if gate.Kind == 0 {
			continue
		}
		dto.Projects[index].GateWritten = true
		if gate.Kind != yaml.MappingNode {
			continue
		}
		for position := 0; position+1 < len(gate.Content); position += 2 {
			if gate.Content[position+1].Tag == "!!null" {
				dto.Projects[index].Gate.writeEmpty(gate.Content[position].Value)
			}
		}
	}
	return nil
}
