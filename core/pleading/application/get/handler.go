package get

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Handler struct {
	getter   Finder
	verdicts Verdicts
}

func NewHandler(getter Finder, verdicts Verdicts) *Handler {
	if getter == nil {
		panic("query/pleading/get: getter must not be nil")
	}
	if verdicts == nil {
		panic("query/pleading/get: verdicts must not be nil")
	}
	return &Handler{getter: getter, verdicts: verdicts}
}

func (h *Handler) Execute(ctx context.Context, query Query) (*PleadingDetail, error) {
	tenantID, err := tenant.ParseTenantID(query.TenantID())
	if err != nil {
		return nil, fmt.Errorf("tenant id: %w", err)
	}
	detail, err := h.getter.GetByID(ctx, tenantID, query.ID())
	if err != nil {
		return nil, fmt.Errorf("get pleading %s: %w", query.ID(), err)
	}
	gate, err := h.verdicts.VerdictOf(ctx, tenantID, detail.ProjectID, detail.CommitSHA)
	if err != nil {
		return nil, fmt.Errorf("verdict of pleading %s: %w", detail.ID, err)
	}
	detail.GateResult = gate
	return detail, nil
}
