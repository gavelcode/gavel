package classify

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	caseFiles casefilerepo.CaseFileRepository
}

func NewHandler(caseFiles casefilerepo.CaseFileRepository) *Handler {
	if caseFiles == nil {
		panic("classify: caseFiles repository must not be nil")
	}
	return &Handler{caseFiles: caseFiles}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	projectID, err := projectvo.ParseProjectID(cmd.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("project id: %w", err)
	}

	previous, err := h.caseFiles.FindFingerprintIDsByBranch(ctx, projectID, cmd.Branch())
	if err != nil {
		return Result{}, fmt.Errorf("load previous fingerprints: %w", err)
	}

	tracking := tracking.ClassifyFindings(cmd.Findings(), previous)
	return Result{Tracking: evidencedto.TrackingFromDomain(tracking)}, nil
}
