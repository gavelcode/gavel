package classify

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	baselines casefilerepo.BaselineRepository
}

func NewHandler(baselines casefilerepo.BaselineRepository) *Handler {
	if baselines == nil {
		panic("classify: baselines repository must not be nil")
	}
	return &Handler{baselines: baselines}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	projectID, err := projectvo.ParseProjectID(cmd.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("project id: %w", err)
	}
	branch, err := casefilevo.NewBranch(cmd.Branch())
	if err != nil {
		return Result{}, fmt.Errorf("branch: %w", err)
	}

	var previous []finding.FingerprintID
	known, err := h.baselines.FindByBranch(ctx, tenantID, projectID, branch)
	switch {
	case errors.Is(err, baseline.ErrBaselineNotFound):
	case err != nil:
		return Result{}, fmt.Errorf("load previous fingerprints: %w", err)
	default:
		previous = fingerprintsOf(known.Standing().Fingerprints())
	}

	classified := tracking.ClassifyFindings(cmd.Findings(), previous)
	return Result{Tracking: evidencedto.TrackingFromDomain(classified)}, nil
}

func fingerprintsOf(values []string) []finding.FingerprintID {
	fingerprints := make([]finding.FingerprintID, 0, len(values))
	for _, value := range values {
		fingerprint, err := finding.NewFingerprintID(value)
		if err != nil {
			continue
		}
		fingerprints = append(fingerprints, fingerprint)
	}
	return fingerprints
}
