package judgingpolicy

import (
	"fmt"
	"slices"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
)

type Policy struct {
	defaultBranch casefilevo.Branch
	former        []casefilevo.Branch
	gate          qualitygate.Gate
}

type Option func(*Policy)

func WithFormerDefaultBranches(former []casefilevo.Branch) Option {
	return func(policy *Policy) { policy.former = slices.Clone(former) }
}

func New(defaultBranch casefilevo.Branch, gate qualitygate.Gate, opts ...Option) (Policy, error) {
	if defaultBranch.IsZero() {
		return Policy{}, fmt.Errorf("%w: default branch must not be empty", ErrInvalidPolicy)
	}
	policy := Policy{defaultBranch: defaultBranch, gate: gate}
	for _, opt := range opts {
		opt(&policy)
	}
	for index, former := range policy.former {
		if former.IsZero() {
			return Policy{}, fmt.Errorf("%w: a former default branch must not be empty", ErrInvalidPolicy)
		}
		if former.Equal(defaultBranch) {
			return Policy{}, fmt.Errorf("%w: the default branch %s is also listed as a former one", ErrInvalidPolicy, defaultBranch)
		}
		if slices.ContainsFunc(policy.former[:index], former.Equal) {
			return Policy{}, fmt.Errorf("%w: former default branch %s is listed twice", ErrInvalidPolicy, former)
		}
	}
	return policy, nil
}

func (policy Policy) DefaultBranch() casefilevo.Branch { return policy.defaultBranch }

func (policy Policy) FormerDefaultBranches() []casefilevo.Branch { return slices.Clone(policy.former) }

func (policy Policy) ReferenceBranches() []casefilevo.Branch {
	return append([]casefilevo.Branch{policy.defaultBranch}, policy.former...)
}

func (policy Policy) Gate() qualitygate.Gate { return policy.gate }
