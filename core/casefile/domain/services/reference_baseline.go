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

func ReferenceBaseline(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
) (baseline.Baseline, bool, error) {
	own, err := baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if err == nil {
		return own, true, nil
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		return baseline.Baseline{}, false, fmt.Errorf("find baseline of %s: %w", branch, err)
	}
	if branch.Equal(defaultBranch) {
		return baseline.Baseline{}, false, nil
	}
	fallback, err := baselines.FindByBranch(ctx, tenantID, projectID, defaultBranch)
	if err == nil {
		return fallback, true, nil
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		return baseline.Baseline{}, false, fmt.Errorf("find baseline of %s: %w", defaultBranch, err)
	}
	return baseline.Baseline{}, false, nil
}
