package judgingpolicy

import (
	"fmt"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
)

type Policy struct {
	defaultBranch casefilevo.Branch
	gate          qualitygate.Gate
}

func New(defaultBranch casefilevo.Branch, gate qualitygate.Gate) (Policy, error) {
	if defaultBranch.IsZero() {
		return Policy{}, fmt.Errorf("%w: default branch must not be empty", ErrInvalidPolicy)
	}
	return Policy{defaultBranch: defaultBranch, gate: gate}, nil
}

func (policy Policy) DefaultBranch() casefilevo.Branch { return policy.defaultBranch }

func (policy Policy) Gate() qualitygate.Gate { return policy.gate }
