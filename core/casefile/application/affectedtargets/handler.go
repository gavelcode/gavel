package affectedtargets

import (
	"context"
	"fmt"
)

const noTargetOwnsTheFiles = "no Bazel target owns the changed files"

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("affectedtargets: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	targets, incomplete, err := h.finder.FindAffectedTargets(ctx, query.Workspace(), query.Files(), "")
	if err != nil && incomplete != "" {
		return Result{Incomplete: incomplete, Cause: fmt.Errorf("find the targets affected by %d files: %w", len(query.Files()), err)}, nil
	}
	if err != nil {
		return Result{}, fmt.Errorf("find the targets affected by %d files: %w", len(query.Files()), err)
	}
	if len(targets) == 0 && incomplete == "" {
		incomplete = noTargetOwnsTheFiles
	}
	return Result{Targets: targets, Incomplete: incomplete}, nil
}
