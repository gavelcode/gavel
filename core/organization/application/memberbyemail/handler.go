package memberbyemail

import (
	"context"
	"fmt"

	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("organization/memberbyemail: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	email, err := uservo.NewEmail(query.Email())
	if err != nil {
		return Result{}, fmt.Errorf("parse email: %w", err)
	}
	found, err := h.finder.ByTenantAndEmail(ctx, query.TenantID(), email)
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	return Result{Member: found}, nil
}
