package sarif

import (
	"encoding/json"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

type archDocument struct {
	Runs []archRun `json:"runs"`
}

type archRun struct {
	Results    []archResult   `json:"results"`
	Properties archRunDetails `json:"properties"`
}

type archRunDetails struct {
	LayerDependencies *[]archLayerDependency `json:"layerDependencies"`
}

type archLayerDependency struct {
	SourceLayer string `json:"sourceLayer"`
	TargetLayer string `json:"targetLayer"`
	SourcePkg   string `json:"sourcePkg"`
	TargetPkg   string `json:"targetPkg"`
	File        string `json:"file"`
	Line        int    `json:"line"`
}

type archResult struct {
	RuleID     string         `json:"ruleId"`
	Message    message        `json:"message"`
	Properties archProperties `json:"properties"`
}

type archProperties struct {
	SourcePkg   string `json:"sourcePkg"`
	TargetPkg   string `json:"targetPkg"`
	SourceLayer string `json:"sourceLayer"`
	TargetLayer string `json:"targetLayer"`
}

func ParseArchitectureViolations(data []byte) ([]evidencedto.Violation, error) {
	var doc archDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("decode architecture violations: %w", err)
	}
	var violations []evidencedto.Violation
	for _, run := range doc.Runs {
		for _, result := range run.Results {
			violations = append(violations, evidencedto.Violation{
				Rule:        result.RuleID,
				SourcePkg:   result.Properties.SourcePkg,
				TargetPkg:   result.Properties.TargetPkg,
				SourceLayer: result.Properties.SourceLayer,
				TargetLayer: result.Properties.TargetLayer,
				Message:     result.Message.Text,
			})
		}
	}
	return violations, nil
}

func ParseLayerDependencies(data []byte) ([]evidencedto.LayerDependency, bool, error) {
	var doc archDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, false, fmt.Errorf("read the layer dependencies of the report: %w", err)
	}
	if len(doc.Runs) == 0 {
		return nil, false, nil
	}
	var dependencies []evidencedto.LayerDependency
	for _, run := range doc.Runs {
		if run.Properties.LayerDependencies == nil {
			return nil, false, nil
		}
		for _, reported := range *run.Properties.LayerDependencies {
			dependencies = append(dependencies, evidencedto.LayerDependency(reported))
		}
	}
	return dependencies, true, nil
}
