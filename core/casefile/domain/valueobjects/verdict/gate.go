package verdict

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func AlwaysThere() []evidence.Subtype {
	return []evidence.Subtype{evidence.SubtypeToolExecution, evidence.SubtypeTests}
}

func JudgedByGate(subtypes []string) bool {
	always := AlwaysThere()
	return slices.ContainsFunc(subtypes, func(name string) bool {
		return !slices.ContainsFunc(always, func(subtype evidence.Subtype) bool { return subtype.String() == name })
	})
}

func (v Result) JudgedByGate() bool {
	subtypes := make([]string, 0, len(v.rulings))
	for _, ruling := range v.rulings {
		subtypes = append(subtypes, ruling.Subtype().String())
	}
	return JudgedByGate(subtypes)
}

func NoQualityGateNote(project string) string {
	return fmt.Sprintf("No quality gate is set for %s: nothing was demanded, so PASS says nothing of its quality.", project)
}
