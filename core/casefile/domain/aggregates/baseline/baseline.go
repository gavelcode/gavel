package baseline

import (
	"fmt"
	"time"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Baseline struct {
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	branch    casefilevo.Branch
	standing  standing.Standing
	standsFor time.Time
	startedAt time.Time
	version   int
}

func Seed(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, first standing.Standing) (Baseline, error) {
	return SeedFromRun(tenantID, projectID, branch, first, time.Time{})
}

func SeedFromRun(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, first standing.Standing, commitSeenAt time.Time) (Baseline, error) {
	if err := validateIdentity(tenantID, projectID, branch); err != nil {
		return Baseline{}, err
	}
	return Baseline{tenantID: tenantID, projectID: projectID, branch: branch, standing: first, standsFor: commitSeenAt}, nil
}

func Reconstitute(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, stored standing.Standing, standsFor time.Time, version int) (Baseline, error) {
	if err := validateIdentity(tenantID, projectID, branch); err != nil {
		return Baseline{}, err
	}
	if version < 1 {
		return Baseline{}, fmt.Errorf("%w: a stored baseline has a version of at least 1, got %d", ErrInvalidBaseline, version)
	}
	return Baseline{tenantID: tenantID, projectID: projectID, branch: branch, standing: stored, standsFor: standsFor, version: version}, nil
}

func validateIdentity(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) error {
	if tenantID.IsZero() {
		return fmt.Errorf("%w: tenantID must not be zero", ErrInvalidBaseline)
	}
	if projectID.IsZero() {
		return fmt.Errorf("%w: projectID must not be zero", ErrInvalidBaseline)
	}
	if branch.IsZero() {
		return fmt.Errorf("%w: branch must not be empty", ErrInvalidBaseline)
	}
	return nil
}

func (baseline *Baseline) ApplyVerdict(given offer.Offer) {
	result, current, commitSeenAt := given.Result(), given.Standing(), given.CommitSeenAt()
	if !result.AnalysisCompleted() {
		return
	}
	if commitSeenAt.Before(baseline.standsFor) {
		return
	}
	if startedAt := given.RunStartedAt(); !startedAt.IsZero() {
		if commitSeenAt.Equal(baseline.standsFor) && startedAt.Before(baseline.startedAt) {
			return
		}
		baseline.startedAt = startedAt
	}
	baseline.standsFor = commitSeenAt
	if result.AcceptsWhatWasSeen() {
		baseline.standing = current.AcceptingOnly(baseline.standing, result.AcceptsFindings(), result.AcceptsViolations())
		return
	}
	baseline.standing = baseline.standing.RatchetedBy(current)
}

func (baseline Baseline) TenantID() tenant.TenantID { return baseline.tenantID }

func (baseline Baseline) ProjectID() projectvo.ProjectID { return baseline.projectID }

func (baseline Baseline) Branch() casefilevo.Branch { return baseline.branch }

func (baseline Baseline) Standing() standing.Standing { return baseline.standing }

func (baseline Baseline) StandsFor() time.Time { return baseline.standsFor }

func (baseline Baseline) StandsForRunStartedAt() time.Time { return baseline.startedAt }

func (baseline Baseline) ForRunStartedAt(startedAt time.Time) Baseline {
	baseline.startedAt = startedAt
	return baseline
}

func (baseline Baseline) Version() int { return baseline.version }
