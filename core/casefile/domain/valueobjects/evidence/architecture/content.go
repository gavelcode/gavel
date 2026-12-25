package architecture

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Content struct {
	violations []Violation
}

func NewContent(violations []Violation) (Content, error) {
	kept := make([]Violation, 0, len(violations))
	seen := make(map[Violation]struct{}, len(violations))
	for _, candidate := range violations {
		if _, repeated := seen[candidate]; repeated {
			continue
		}
		seen[candidate] = struct{}{}
		kept = append(kept, candidate)
	}

	return Content{
		violations: kept,
	}, nil
}

func (ac Content) Type() evidence.Type {
	return evidence.TypeArchitecture
}

func (ac Content) Subtype() evidence.Subtype {
	return evidence.SubtypeArchitecture
}

func (ac Content) Violations() []Violation {
	copied := make([]Violation, len(ac.violations))
	copy(copied, ac.violations)
	return copied
}

func (ac Content) DistinctIDs() []string {
	ids := make([]string, 0, len(ac.violations))
	seen := make(map[string]struct{}, len(ac.violations))
	for _, held := range ac.violations {
		id := held.ID()
		if _, repeated := seen[id]; repeated {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func (ac Content) Merge(other evidence.Content) (evidence.Content, error) {
	otherArchitecture, ok := other.(Content)
	if !ok {
		return nil, fmt.Errorf("%w: cannot merge architecture content with %T", ErrInvalidViolation, other)
	}
	merged := make([]Violation, 0, len(ac.violations)+len(otherArchitecture.violations))
	merged = append(merged, ac.violations...)
	merged = append(merged, otherArchitecture.violations...)
	return NewContent(merged)
}

func (ac Content) Equal(other evidence.Content) bool {
	same, ok := other.(Content)
	if !ok {
		return false
	}
	return slices.Equal(ac.violations, same.violations)
}
