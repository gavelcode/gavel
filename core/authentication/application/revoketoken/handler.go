package revoketoken

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Handler struct {
	tokens repositories.APITokenRepository
}

func NewHandler(tokens repositories.APITokenRepository) *Handler {
	if tokens == nil {
		panic("authentication/revoketoken: tokens repository must not be nil")
	}
	return &Handler{tokens: tokens}
}

const maxTries = 3

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	var err error
	for try := 0; try < maxTries; try++ {
		var result Result
		result, err = h.revoke(ctx, cmd)
		if !errors.Is(err, apitoken.ErrConcurrentUpdate) {
			return result, err
		}
	}
	return Result{}, err
}

func (h *Handler) revoke(ctx context.Context, cmd Command) (Result, error) {
	callerID := cmd.CallerUserID()
	token, err := h.tokens.ByID(ctx, cmd.TokenID())
	if err != nil {
		return Result{}, fmt.Errorf("find token: %w", err)
	}
	if !token.UserID().Equal(callerID) {
		return Result{}, fmt.Errorf("%w: token belongs to %s, caller is %s", ErrTokenOfSomebodyElse, token.UserID(), callerID)
	}
	if err := token.Revoke(cmd.OccurredAt()); err != nil {
		return Result{}, fmt.Errorf("revoke token: %w", err)
	}

	events := token.Events()
	token.ClearEvents()

	if err := h.tokens.Save(ctx, token); err != nil {
		return Result{}, fmt.Errorf("save token: %w", err)
	}

	return Result{
		TokenID: token.ID().String(),
		Events:  event.EventsFromDomain(events),
	}, nil
}
