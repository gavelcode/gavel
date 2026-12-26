package memberbyemail

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/repositories"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Handler struct {
	users repositories.UserRepository
}

func NewHandler(users repositories.UserRepository) *Handler {
	if users == nil {
		panic("organization/memberbyemail: users repository must not be nil")
	}
	return &Handler{users: users}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	email, err := uservo.NewEmail(query.Email())
	if err != nil {
		return Result{}, err
	}
	found, err := h.users.ByEmail(ctx, query.TenantID(), email)
	if err != nil {
		return Result{}, fmt.Errorf("find member: %w", err)
	}
	return Result{
		UserID:      found.ID().String(),
		TenantID:    found.TenantID().String(),
		Email:       found.Email().String(),
		DisplayName: found.DisplayName(),
		Role:        found.Role().String(),
	}, nil
}
