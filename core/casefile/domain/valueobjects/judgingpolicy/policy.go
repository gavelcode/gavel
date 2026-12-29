package judgingpolicy

import (
	"slices"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
)

type Policy struct {
	followed Followed
	gate     qualitygate.Gate
}

type Option func(*options)

type options struct {
	former []casefilevo.Branch
}

func WithFormerDefaultBranches(former []casefilevo.Branch) Option {
	return func(chosen *options) { chosen.former = slices.Clone(former) }
}

func New(defaultBranch casefilevo.Branch, gate qualitygate.Gate, opts ...Option) (Policy, error) {
	var chosen options
	for _, opt := range opts {
		opt(&chosen)
	}
	followed, err := Follow(defaultBranch, chosen.former...)
	if err != nil {
		return Policy{}, err
	}
	return Policy{followed: followed, gate: gate}, nil
}

func (policy Policy) Followed() Followed { return policy.followed }

func (policy Policy) DefaultBranch() casefilevo.Branch {
	if len(policy.followed.branches) == 0 {
		return casefilevo.Branch{}
	}
	return policy.followed.branches[0]
}

func (policy Policy) FormerDefaultBranches() []casefilevo.Branch {
	if len(policy.followed.branches) == 0 {
		return nil
	}
	return slices.Clone(policy.followed.branches[1:])
}

func (policy Policy) ReferenceBranches() []casefilevo.Branch { return policy.followed.Branches() }

func (policy Policy) Gate() qualitygate.Gate { return policy.gate }
