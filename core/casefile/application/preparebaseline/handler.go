package preparebaseline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	baselines  BaselineRepository
	fetcher    BaselineFetcher
	serverOnly bool
	strict     bool
	log        *slog.Logger
}

func NewHandler(baselines BaselineRepository, opts ...HandlerOption) *Handler {
	if baselines == nil {
		panic("preparebaseline: baselines repository must not be nil")
	}
	h := &Handler{baselines: baselines, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

type HandlerOption func(*Handler)

func WithFetcher(f BaselineFetcher) HandlerOption {
	return func(h *Handler) { h.fetcher = f }
}

func WithOnlyTheServerBaseline() HandlerOption {
	return func(h *Handler) { h.serverOnly = true }
}

func WithFailWhenTheServerBaselineIsUnreadable() HandlerOption {
	return func(h *Handler) { h.strict = true }
}

func WithBaselineLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID := cmd.TenantID()

	projects := cmd.Projects()
	baselines := make([]ProjectBaseline, 0, len(projects))
	for _, input := range projects {
		prepared, err := h.prepareProject(ctx, tenantID, input)
		if err != nil {
			return Result{}, err
		}
		baselines = append(baselines, prepared)
	}
	return Result{Baselines: baselines}, nil
}

func (h *Handler) prepareProject(ctx context.Context, tenantID tenant.TenantID, input Project) (ProjectBaseline, error) {
	projectID := input.ID
	branch, err := casefilevo.NewBranch(input.DefaultBranch)
	if err != nil {
		h.log.WarnContext(ctx, "invalid default branch for baseline", "project", input.Name, "error", err)
		return ProjectBaseline{ProjectName: input.Name}, nil
	}

	if h.fetcher != nil {
		remote, err := h.fetcher.FetchBaseline(ctx, input.Key, input.DefaultBranch)
		switch {
		case errors.Is(err, ErrRemoteBaselineNotFound):
			h.log.DebugContext(ctx, "the server has no baseline for the project", "project", input.Name)
		case err != nil && h.strict:
			return ProjectBaseline{}, fmt.Errorf("read the baseline of project %s from the server: %w", input.Name, err)
		case err != nil:
			h.log.WarnContext(ctx, "server baseline unavailable", "project", input.Name, "error", err)
		case remote != nil && remote.HasPrevious:
			return h.adoptRemote(ctx, tenantID, projectID, branch, input, remote)
		default:
			h.log.DebugContext(ctx, "the baseline on the server has no previous run", "project", input.Name)
		}
	}
	if h.serverOnly {
		if err := h.stage(ctx, tenantID, projectID, branch, standing.Standing{}); err != nil {
			return ProjectBaseline{}, fmt.Errorf("stage an empty baseline for project %s: %w", input.Name, err)
		}
		return ProjectBaseline{ProjectName: input.Name}, nil
	}
	return h.useLocal(ctx, tenantID, projectID, branch, input)
}

func (h *Handler) adoptRemote(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, input Project, remote *RemoteBaseline) (ProjectBaseline, error) {
	filed, err := standing.KnownFindings(remote.Fingerprints)
	if err != nil {
		return ProjectBaseline{}, fmt.Errorf("file the baseline of project %s published by the server: %w", input.Name, err)
	}
	coverage, err := remote.coverage()
	if err != nil {
		return ProjectBaseline{}, fmt.Errorf("read the coverage of the baseline of project %s published by the server: %w", input.Name, err)
	}
	published := standing.New(filed, remote.archViolations(), coverage)
	if err := h.stage(ctx, tenantID, projectID, branch, published); err != nil {
		return ProjectBaseline{}, fmt.Errorf("stage the baseline of project %s published by the server: %w", input.Name, err)
	}
	return ProjectBaseline{
		ProjectName:      input.Name,
		FingerprintCount: len(published.Fingerprints()),
		ArchIDs:          published.ViolationIDs(),
		HasPrevious:      true,
		Source:           "server",
	}, nil
}

func (h *Handler) stage(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, published standing.Standing) error {
	seeded, err := baseline.Seed(tenantID, projectID, branch, published)
	if err != nil {
		return fmt.Errorf("seed baseline: %w", err)
	}
	if err := h.baselines.Stage(ctx, seeded); err != nil {
		return fmt.Errorf("stage baseline: %w", err)
	}
	return nil
}

func (h *Handler) useLocal(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, input Project) (ProjectBaseline, error) {
	own, err := h.baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		h.log.DebugContext(ctx, "no baseline found", "project", input.Name)
		return ProjectBaseline{ProjectName: input.Name}, nil
	}
	if err != nil {
		return ProjectBaseline{}, fmt.Errorf("read the baseline of project %s: %w", input.Name, err)
	}
	if own.Standing().IsEmpty() {
		h.log.DebugContext(ctx, "no baseline found", "project", input.Name)
		return ProjectBaseline{ProjectName: input.Name}, nil
	}
	return ProjectBaseline{
		ProjectName:      input.Name,
		FingerprintCount: len(own.Standing().Fingerprints()),
		ArchIDs:          own.Standing().ViolationIDs(),
		HasPrevious:      true,
		Source:           "local",
	}, nil
}
