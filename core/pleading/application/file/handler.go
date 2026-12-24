package file

import (
	"context"
	"fmt"

	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingrepo "github.com/usegavel/gavel/core/pleading/domain/repositories"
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
	pleading, err := pleadingagg.FilePleading(
		cmd.TenantID(), cmd.ProjectID(), cmd.Number(), cmd.Title(), cmd.Petitioner(),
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
