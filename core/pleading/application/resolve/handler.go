package resolve

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/repositories"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	pleadings repositories.PleadingRepository
}

func NewHandler(pleadings repositories.PleadingRepository) *Handler {
	if pleadings == nil {
		panic("resolve: pleadings repository must not be nil")
	}
	return &Handler{pleadings: pleadings}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("resolve pleading: %w", err)
	}

	id, err := valueobjects.ParsePleadingID(cmd.PleadingID())
	if err != nil {
		return Result{}, fmt.Errorf("resolve pleading: %w", err)
	}

	pleading, err := h.pleadings.FindByID(ctx, tenantID, id)
	if err != nil {
		return Result{}, fmt.Errorf("load pleading: %w", err)
	}

	target, err := valueobjects.NewStatus(cmd.Outcome())
	if err != nil {
		return Result{}, fmt.Errorf("resolve pleading: %w", err)
	}

	if pleading.Status().Equal(target) {
		return Result{Changed: false, Status: pleading.Status().String()}, nil
	}

	if err := applyTransition(&pleading, target, time.Now().UTC()); err != nil {
		return Result{}, fmt.Errorf("resolve pleading: %w", err)
	}

	events := pleading.Events()
	pleading.ClearEvents()

	if err := h.pleadings.Save(ctx, pleading); err != nil {
		return Result{}, fmt.Errorf("save pleading: %w", err)
	}

	return Result{
		Changed: true,
		Status:  pleading.Status().String(),
		Events:  event.EventsFromDomain(events),
	}, nil
}

func applyTransition(p *aggregates.Pleading, target valueobjects.Status, occurredAt time.Time) error {
	switch target {
	case valueobjects.StatusMerged:
		return p.MarkMerged(occurredAt)
	case valueobjects.StatusClosed:
		return p.MarkClosed(occurredAt)
	default:
		return fmt.Errorf("%w: unsupported target status %q", aggregates.ErrInvalidTransition, target)
	}
}
