package removeexpiredsessions

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/authentication/domain/repositories"
)

type Handler struct {
	sessions repositories.SessionRepository
}

func NewHandler(sessions repositories.SessionRepository) *Handler {
	if sessions == nil {
		panic("authentication/removeexpiredsessions: sessions repository must not be nil")
	}
	return &Handler{sessions: sessions}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	removed, err := h.sessions.DeleteExpired(ctx, cmd.At())
	if err != nil {
		return Result{}, fmt.Errorf("remove the sessions that ended before %s: %w", cmd.At().Format(time.RFC3339), err)
	}
	return Result{Removed: removed}, nil
}
