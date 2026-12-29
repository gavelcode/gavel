package evidencedto

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
)

type Architecture struct {
	Violations []Violation
}

func fromDomainArchitecture(c architecture.Content) Architecture {
	violations := c.Violations()
	out := make([]Violation, 0, len(violations))
	for _, held := range violations {
		out = append(out, Violation{
			Rule:        held.Rule(),
			SourcePkg:   held.SourcePkg(),
			TargetPkg:   held.TargetPkg(),
			SourceLayer: held.Layers().Source(),
			TargetLayer: held.Layers().Target(),
			Message:     held.Message(),
		})
	}
	return Architecture{Violations: out}
}

func toDomainArchitecture(in Architecture) (architecture.Content, error) {
	violations := make([]architecture.Violation, 0, len(in.Violations))
	for i, stated := range in.Violations {
		av, err := architecture.NewViolation(stated.Rule, stated.SourcePkg, stated.TargetPkg, stated.Message, architecture.BetweenLayers(stated.SourceLayer, stated.TargetLayer))
		if err != nil {
			return architecture.Content{}, fmt.Errorf("violations[%d]: %w", i, err)
		}
		violations = append(violations, av)
	}
	content, err := architecture.NewContent(violations)
	if err != nil {
		return architecture.Content{}, fmt.Errorf("architecture evidence: %w", err)
	}
	return content, nil
}
