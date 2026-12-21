package file

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingrepo "github.com/usegavel/gavel/core/pleading/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	pleadings pleadingrepo.PleadingRepository
}

func NewHandler(pleadings pleadingrepo.PleadingRepository) *Handler {
	if pleadings == nil {
		panic("file: pleadings repository must not be nil")
	}
	return &Handler{pleadings: pleadings}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("file pleading: %w", err)
	}

	projectID, err := projectvo.ParseProjectID(cmd.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("file pleading: %w", err)
	}

	pleading, err := pleadingagg.FilePleading(
		tenantID, projectID, cmd.Number(), cmd.Title(), cmd.Petitioner(),
		cmd.SourceBranch(), cmd.TargetBranch(), cmd.CommitSHA(),
	)
	if err != nil {
		return Result{}, fmt.Errorf("file pleading: %w", err)
	}

	events := pleading.Events()
	pleading.ClearEvents()

	if err := h.pleadings.Save(ctx, pleading); err != nil {
		return Result{}, fmt.Errorf("save pleading: %w", err)
	}

	return Result{
		PleadingID: pleading.ID().String(),
		Status:     pleading.Status().String(),
		Events:     event.EventsFromDomain(events),
	}, nil
}
