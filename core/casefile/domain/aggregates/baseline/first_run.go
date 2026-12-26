package baseline

import (
	"fmt"
	"time"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type FirstRunBaselines struct {
	own           Baseline
	defaultBranch *Baseline
}

func OfFirstRun(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch, defaultBranch casefilevo.Branch, judged verdict.Result, observed, reference standing.Standing, standsFor time.Time) (FirstRunBaselines, error) {
	if defaultBranch.IsZero() {
		return FirstRunBaselines{}, fmt.Errorf("%w: the default branch must not be empty", ErrInvalidBaseline)
	}
	first, err := startingFrom(tenantID, projectID, branch, judged, observed, reference, standsFor)
	if err != nil {
		return FirstRunBaselines{}, err
	}
	own, err := SeedFromRun(tenantID, projectID, branch, first, standsFor)
	if err != nil {
		return FirstRunBaselines{}, err
	}
	started := FirstRunBaselines{own: own}
	if branch.Equal(defaultBranch) {
		return started, nil
	}
	fallback, err := Seed(tenantID, projectID, defaultBranch, first)
	if err != nil {
		return FirstRunBaselines{}, err
	}
	started.defaultBranch = &fallback
	return started, nil
}

func startingFrom(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, judged verdict.Result, observed, reference standing.Standing, standsFor time.Time) (standing.Standing, error) {
	if reference.IsEmpty() {
		return observed.KeepingUnknownOf(reference), nil
	}
	starting, err := Seed(tenantID, projectID, branch, reference)
	if err != nil {
		return standing.Standing{}, err
	}
	starting.ApplyVerdict(judged, observed, standsFor)
	return starting.Standing(), nil
}

func (started FirstRunBaselines) Own() Baseline { return started.own }

func (started FirstRunBaselines) Default() (Baseline, bool) {
	if started.defaultBranch == nil {
		return Baseline{}, false
	}
	return *started.defaultBranch, true
}
