package baseline

import (
	"fmt"
	"time"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type FirstRunBaselines struct {
	own           Baseline
	defaultBranch *Baseline
}

func OfFirstRun(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch, defaultBranch casefilevo.Branch, observed, reference standing.Standing, standsFor time.Time) (FirstRunBaselines, error) {
	if defaultBranch.IsZero() {
		return FirstRunBaselines{}, fmt.Errorf("%w: the default branch must not be empty", ErrInvalidBaseline)
	}
	first := observed.KeepingUnknownOf(reference)
	own, err := SeedFromRun(tenantID, projectID, branch, first, standsFor)
	if err != nil {
		return FirstRunBaselines{}, err
	}
	started := FirstRunBaselines{own: own}
	if branch.Equal(defaultBranch) {
		return started, nil
	}
	fallback, err := SeedFromRun(tenantID, projectID, defaultBranch, first, standsFor)
	if err != nil {
		return FirstRunBaselines{}, err
	}
	started.defaultBranch = &fallback
	return started, nil
}

func (started FirstRunBaselines) Own() Baseline { return started.own }

func (started FirstRunBaselines) Default() (Baseline, bool) {
	if started.defaultBranch == nil {
		return Baseline{}, false
	}
	return *started.defaultBranch, true
}
