package qualitygate

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
)

type ForbiddenList struct {
	forbidden []string
}

func NewForbiddenList(forbidden []string) (ForbiddenList, error) {
	if len(forbidden) == 0 {
		return ForbiddenList{}, fmt.Errorf("%w: forbidden list must not be empty", ErrInvalidStrategy)
	}
	copied := make([]string, len(forbidden))
	copy(copied, forbidden)
	return ForbiddenList{forbidden: copied}, nil
}

func (f ForbiddenList) Forbidden() []string {
	copied := make([]string, len(f.forbidden))
	copy(copied, f.forbidden)
	return copied
}

func (f ForbiddenList) Evaluate(content evidence.Content) Outcome {
	lc, ok := content.(license.Content)
	if !ok {
		return foreignEvidence(content)
	}
	offending := f.findOffending(lc.Dependencies())
	if len(offending) == 0 {
		return NewOutcome(true, "")
	}
	return NewOutcome(false, fmt.Sprintf("forbidden licenses: %s", strings.Join(offending, ", ")))
}

func (f ForbiddenList) findOffending(deps []license.Dependency) []string {
	forbiddenSet := make(map[string]bool, len(f.forbidden))
	for _, lic := range f.forbidden {
		forbiddenSet[lic] = true
	}

	var offending []string
	for _, dep := range deps {
		if forbiddenSet[dep.License()] {
			offending = append(offending, fmt.Sprintf("%s (%s)", dep.Name(), dep.License()))
		}
	}
	return offending
}
