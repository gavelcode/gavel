package judgingpolicy

import (
	"fmt"
	"slices"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

type Followed struct {
	branches []casefilevo.Branch
}

func Follow(defaultBranch casefilevo.Branch, former ...casefilevo.Branch) (Followed, error) {
	if defaultBranch.IsZero() {
		return Followed{}, fmt.Errorf("%w: default branch must not be empty", ErrInvalidPolicy)
	}
	for index, each := range former {
		if each.IsZero() {
			return Followed{}, fmt.Errorf("%w: a former default branch must not be empty", ErrInvalidPolicy)
		}
		if each.Equal(defaultBranch) {
			return Followed{}, fmt.Errorf("%w: the default branch %s is also listed as a former one", ErrInvalidPolicy, defaultBranch)
		}
		if slices.ContainsFunc(former[:index], each.Equal) {
			return Followed{}, fmt.Errorf("%w: former default branch %s is listed twice", ErrInvalidPolicy, each)
		}
	}
	return Followed{branches: append([]casefilevo.Branch{defaultBranch}, former...)}, nil
}

func (followed Followed) Branches() []casefilevo.Branch { return slices.Clone(followed.branches) }

type Shown struct {
	branch   casefilevo.Branch
	standsIn bool
}

func (shown Shown) Branch() casefilevo.Branch { return shown.branch }

func (shown Shown) StandsIn() bool { return shown.standsIn }

func (followed Followed) Showing(withRuns []casefilevo.Branch) (Shown, bool) {
	for position, each := range followed.branches {
		if slices.ContainsFunc(withRuns, each.Equal) {
			return Shown{branch: each, standsIn: position > 0}, true
		}
	}
	return Shown{}, false
}
