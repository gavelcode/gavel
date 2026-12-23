package baseline

import (
	"fmt"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Baseline struct {
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	branch    casefilevo.Branch
	standing  standing.Standing
	version   int
}

func Seed(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, first standing.Standing) (Baseline, error) {
	if err := validateIdentity(tenantID, projectID, branch); err != nil {
		return Baseline{}, err
	}
	return Baseline{tenantID: tenantID, projectID: projectID, branch: branch, standing: first}, nil
}

func Reconstitute(tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, stored standing.Standing, version int) (Baseline, error) {
	if err := validateIdentity(tenantID, projectID, branch); err != nil {
		return Baseline{}, err
	}
	if version < 1 {
		return Baseline{}, fmt.Errorf("%w: a stored baseline has a version of at least 1, got %d", ErrInvalidBaseline, version)
	}
	return Baseline{tenantID: tenantID, projectID: projectID, branch: branch, standing: stored, version: version}, nil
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

func (baseline *Baseline) ApplyVerdict(result verdict.Result, current standing.Standing) {
	if !result.AnalysisCompleted() {
		return
	}
	if result.Outcome().ShouldRecordAsBaseline() {
		baseline.standing = current.KeepingViolationsOf(baseline.standing).KeepingCoverageOf(baseline.standing)
		return
	}
	baseline.standing = baseline.standing.RetainingOnly(current)
}

func (baseline *Baseline) Adopt(published standing.Standing) {
	baseline.standing = published.KeepingViolationsOf(baseline.standing).KeepingCoverageOf(baseline.standing)
}

func (baseline *Baseline) Forget() {
	baseline.standing = standing.Standing{}
}

func (baseline Baseline) Compare(fingerprints []string) tracking.IdentifierResult {
	return tracking.ClassifyIdentifiers(fingerprints, baseline.standing.Fingerprints())
}

func (baseline Baseline) CompareViolations(ids []string) tracking.IdentifierResult {
	return tracking.ClassifyIdentifiers(ids, baseline.standing.Violations().IDs())
}

func (baseline Baseline) Classify(findings []finding.Finding) tracking.Result {
	known := baseline.standing.Fingerprints()
	previous := make([]finding.FingerprintID, 0, len(known))
	for _, value := range known {
		fingerprint, err := finding.NewFingerprintID(value)
		if err != nil {
			continue
		}
		previous = append(previous, fingerprint)
	}
	return tracking.ClassifyFindings(findings, previous)
}

func (baseline Baseline) TenantID() tenant.TenantID { return baseline.tenantID }

func (baseline Baseline) ProjectID() projectvo.ProjectID { return baseline.projectID }

func (baseline Baseline) Branch() casefilevo.Branch { return baseline.branch }

func (baseline Baseline) Standing() standing.Standing { return baseline.standing }

func (baseline Baseline) Version() int { return baseline.version }
