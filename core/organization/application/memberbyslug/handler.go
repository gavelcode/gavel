package memberbyslug

import (
	"context"
	"fmt"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("organization/memberbyslug: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	slug, err := tenantvo.NewSlug(query.TenantSlug())
	if err != nil {
		return Result{}, fmt.Errorf("parse tenant slug: %w", err)
	}
	email, err := uservo.NewEmail(query.Email())
	if err != nil {
		return Result{}, fmt.Errorf("parse email: %w", err)
	}
	found, err := h.finder.BySlugAndEmail(ctx, slug, email)
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	return Result{Member: found}, nil
}
