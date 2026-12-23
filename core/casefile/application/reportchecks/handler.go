package reportchecks

import (
	"context"
	"fmt"
)

type Handler struct {
	publisher Publisher
}

func NewHandler(publisher Publisher) *Handler {
	if publisher == nil {
		panic("reportchecks: publisher must not be nil")
	}
	return &Handler{publisher: publisher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	checkRun := cmd.CheckRun()
	published, err := h.publisher.Publish(ctx, checkRun)
	if err != nil {
		return Result{}, fmt.Errorf("publish check run: %w", err)
	}
	if cmd.PRNumber() > 0 {
		if err := h.publisher.UpsertComment(ctx, cmd.PRNumber(), checkRun.Summary); err != nil {
			return Result{}, fmt.Errorf("update comment: %w", err)
		}
	}
	return Result{URL: published.URL}, nil
}
