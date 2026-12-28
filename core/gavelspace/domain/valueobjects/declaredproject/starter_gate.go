package declaredproject

import "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"

const starterCoverageMin = 60.0

func StarterGate(selection map[string][]string) []GateRule {
	var analyzers, architecture bool
	for _, tools := range selection {
		for _, tool := range tools {
			if tool == analysisplan.ArchitectureTool {
				architecture = true
			} else {
				analyzers = true
			}
		}
	}
	zero := 0
	minimum := starterCoverageMin
	var gate []GateRule
	if analyzers {
		gate = append(gate, FindingsRule(&zero, nil, nil, nil))
	}
	gate = append(gate, CoverageRule(&minimum, nil))
	if architecture {
		gate = append(gate, ViolationsRule(&zero, nil))
	}
	return gate
}
