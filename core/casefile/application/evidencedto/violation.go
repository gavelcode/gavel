package evidencedto

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"

type Violation struct {
	Rule        string
	SourcePkg   string
	TargetPkg   string
	SourceLayer string
	TargetLayer string
	Message     string
}

func ExtractViolations(ev *Evidence) []Violation {
	if ev == nil || ev.Architecture == nil {
		return nil
	}
	return ev.Architecture.Violations
}

func NewViolations(violations []Violation, newIDs map[string]bool) []Violation {
	var kept []Violation
	for _, violation := range violations {
		if newIDs[violation.ID()] {
			kept = append(kept, violation)
		}
	}
	return kept
}

func (v Violation) ID() string {
	return architecture.NewViolationID(v.Rule, v.SourcePkg, v.TargetPkg, architecture.LayersBetween(v.SourceLayer, v.TargetLayer)).String()
}
