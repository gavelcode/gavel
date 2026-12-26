package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func FirstBaselineOf(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branches []casefilevo.Branch,
) (baseline.Baseline, bool, error) {
	for _, branch := range branches {
		found, err := baselines.FindByBranch(ctx, tenantID, projectID, branch)
		if err == nil {
			return found, true, nil
		}
		if !errors.Is(err, baseline.ErrBaselineNotFound) {
			return baseline.Baseline{}, false, fmt.Errorf("find baseline of %s: %w", branch, err)
		}
	}
	return baseline.Baseline{}, false, nil
}
