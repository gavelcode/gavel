package listserverruns

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

type Handler struct {
	finder Finder
	keys   ProjectKeys
	log    *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(finder Finder, keys ProjectKeys, opts ...HandlerOption) *Handler {
	if finder == nil {
		panic("listserverruns: finder must not be nil")
	}
	if keys == nil {
		panic("listserverruns: project keys must not be nil")
	}
	handler := &Handler{finder: finder, keys: keys, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	project := h.keyOf(ctx, query.Project())
	branch := query.Branch()
	if branch == "" && !query.AllBranches() {
		defaultBranch, err := h.finder.DefaultBranch(ctx, project)
		if err != nil {
			return Result{}, fmt.Errorf("find the default branch of project %s: %w", project, refusedBy(err))
		}
		if defaultBranch == "" {
			return Result{}, NoDefaultBranchError{Project: project}
		}
		branch = defaultBranch
	}
	runs, err := h.finder.ListRuns(ctx, project, branch, query.Limit())
	if err != nil {
		return Result{}, fmt.Errorf("list runs: %w", refusedBy(err))
	}
	trend, err := trendOf(runs)
	if err != nil {
		return Result{}, fmt.Errorf("work out the trend of the runs of %s: %w", project, err)
	}
	return Result{Branch: branch, AllBranches: query.AllBranches(), Runs: runs, Trend: trend, Notes: notesOf(project, runs)}, nil
}

func (h *Handler) keyOf(ctx context.Context, project string) string {
	key, found, err := h.keys.KeyOf(ctx, project)
	if err != nil {
		h.log.DebugContext(ctx, "gavel.yaml not read, the project is taken as the key", "project", project, "error", err)
		return project
	}
	if !found {
		return project
	}
	return key
}

func notesOf(project string, runs []RunView) []string {
	if slices.ContainsFunc(runs, func(run RunView) bool { return run.Approved() && !run.JudgedByGate }) {
		return []string{judgeworkspace.NoQualityGateText(project)}
	}
	return nil
}
