package verdict

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Basis struct {
	subtypes []evidence.Subtype
}

func NewBasis(names []string) (Basis, error) {
	subtypes := make([]evidence.Subtype, 0, len(names))
	for _, name := range names {
		subtype, err := evidence.NewSubtype(name)
		if err != nil {
			return Basis{}, fmt.Errorf("what a verdict rests on: %w", err)
		}
		subtypes = append(subtypes, subtype)
	}
	return Basis{subtypes: subtypes}, nil
}

func (b Basis) IncludesGate() bool {
	return slices.ContainsFunc(b.subtypes, func(subtype evidence.Subtype) bool {
		return !subtype.Equal(evidence.SubtypeToolExecution) && !subtype.Equal(evidence.SubtypeTests)
	})
}

func (v Result) Basis() Basis {
	subtypes := make([]evidence.Subtype, 0, len(v.rulings))
	for _, ruling := range v.rulings {
		subtypes = append(subtypes, ruling.Subtype())
	}
	return Basis{subtypes: subtypes}
}

func (v Result) JudgedByGate() bool {
	return v.Basis().IncludesGate()
}
