package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func DefaultBranchBaseline(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	defaultBranch casefilevo.Branch,
) (baseline.Baseline, bool, error) {
	found, err := baselines.FindByBranch(ctx, tenantID, projectID, defaultBranch)
	if err == nil {
		return found, true, nil
	}
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		return baseline.Baseline{}, false, nil
	}
	return baseline.Baseline{}, false, fmt.Errorf("find baseline of %s: %w", defaultBranch, err)
}
