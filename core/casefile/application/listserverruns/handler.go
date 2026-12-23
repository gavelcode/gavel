package listserverruns

import "context"

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("listserverruns: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	runs, err := h.finder.ListRuns(ctx, query.Project(), query.Limit())
	if err != nil {
		return Result{}, err
	}
	return Result{Runs: runs}, nil
}
