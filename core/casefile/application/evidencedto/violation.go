package evidencedto

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"

type Violation struct {
	Rule      string
	SourcePkg string
	TargetPkg string
	Message   string
}

func ExtractViolations(ev *Evidence) []Violation {
	if ev == nil || ev.Architecture == nil {
		return nil
	}
	return ev.Architecture.Violations
}

func ExtractArchIDs(violations []Violation) []string {
	ids := make([]string, 0, len(violations))
	for _, v := range violations {
		ids = append(ids, v.ID())
	}
	return ids
}

func (v Violation) ID() string {
	return architecture.NewViolationID(v.Rule, v.SourcePkg, v.TargetPkg).String()
}
