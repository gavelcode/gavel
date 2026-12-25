package baseline

import (
	"fmt"
	"time"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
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
	first := startingStanding(judged, observed, reference)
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

func startingStanding(judged verdict.Result, observed, reference standing.Standing) standing.Standing {
	if reference.IsEmpty() {
		return observed.KeepingUnknownOf(reference)
	}
	if !judged.AnalysisCompleted() {
		return reference
	}
	if judged.Outcome().ShouldRecordAsBaseline() {
		return observed.KeepingUnknownOf(reference)
	}
	return reference.RatchetedBy(observed)
}

func (started FirstRunBaselines) Own() Baseline { return started.own }

func (started FirstRunBaselines) Default() (Baseline, bool) {
	if started.defaultBranch == nil {
		return Baseline{}, false
	}
	return *started.defaultBranch, true
}
