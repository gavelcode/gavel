package sarif

import (
	"encoding/json"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

type archDocument struct {
	Runs []archRun `json:"runs"`
}

type archRun struct {
	Results []archResult `json:"results"`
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
		return nil, err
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
