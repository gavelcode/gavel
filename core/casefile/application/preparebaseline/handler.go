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

func WithBaselineLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}

	var baselines []ProjectBaseline
	for _, input := range cmd.Projects() {
		baselines = append(baselines, h.prepareProject(ctx, tenantID, input))
	}
	return Result{Baselines: baselines}, nil
}

func (h *Handler) prepareProject(ctx context.Context, tenantID tenant.TenantID, input ProjectInput) ProjectBaseline {
	projectID, err := projectvo.ParseProjectID(input.ID)
	if err != nil {
		h.log.WarnContext(ctx, "invalid project id for baseline", "project", input.Name, "error", err)
		return ProjectBaseline{ProjectName: input.Name}
	}
	branch, err := casefilevo.NewBranch(input.DefaultBranch)
	if err != nil {
		h.log.WarnContext(ctx, "invalid default branch for baseline", "project", input.Name, "error", err)
		return ProjectBaseline{ProjectName: input.Name}
	}

	if h.fetcher != nil {
		remote, err := h.fetcher.FetchBaseline(ctx, input.Name, input.DefaultBranch)
		if err != nil {
			h.log.WarnContext(ctx, "server baseline unavailable", "project", input.Name, "error", err)
		} else if remote != nil && remote.HasPrevious {
			return h.adoptRemote(ctx, tenantID, projectID, branch, input, remote)
		}
	}
	if h.serverOnly {
		if err := h.stageEmpty(ctx, tenantID, projectID, branch); err != nil {
			h.log.WarnContext(ctx, "failed to stage the empty baseline", "error", err)
		}
		return ProjectBaseline{ProjectName: input.Name}
	}
	return h.useLocal(ctx, tenantID, projectID, branch, input)
}

func (h *Handler) adoptRemote(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, input ProjectInput, remote *RemoteBaseline) ProjectBaseline {
	published := standing.New(standing.KnownFindings(remote.Fingerprints), remote.archViolations(), standing.Unmeasured())
	adopted, err := h.adopt(ctx, tenantID, projectID, branch, published)
	if err != nil {
		h.log.WarnContext(ctx, "failed to stage server baseline", "error", err)
	}
	return ProjectBaseline{
		ProjectName:      input.Name,
		FingerprintCount: len(adopted.Fingerprints()),
		ArchIDs:          adopted.ViolationIDs(),
		HasPrevious:      true,
		Source:           "server",
	}
}

func (h *Handler) stageEmpty(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) error {
	own, err := h.baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		own, err = baseline.Seed(tenantID, projectID, branch, standing.Standing{})
	}
	if err != nil {
		return fmt.Errorf("find baseline: %w", err)
	}
	own.Forget()
	if err := h.baselines.Stage(ctx, own); err != nil {
		return fmt.Errorf("stage empty baseline: %w", err)
	}
	return nil
}

func (h *Handler) adopt(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, published standing.Standing) (standing.Standing, error) {
	own, err := h.baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		seeded, seedErr := baseline.Seed(tenantID, projectID, branch, published)
		if seedErr != nil {
			return published, fmt.Errorf("seed baseline: %w", seedErr)
		}
		if saveErr := h.baselines.Stage(ctx, seeded); saveErr != nil {
			return published, fmt.Errorf("stage baseline: %w", saveErr)
		}
		return published, nil
	}
	if err != nil {
		return published, fmt.Errorf("find baseline: %w", err)
	}
	own.Adopt(published)
	if err := h.baselines.Stage(ctx, own); err != nil {
		return own.Standing(), fmt.Errorf("stage baseline: %w", err)
	}
	return own.Standing(), nil
}

func (h *Handler) useLocal(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, input ProjectInput) ProjectBaseline {
	own, err := h.baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if err != nil {
		if errors.Is(err, baseline.ErrBaselineNotFound) {
			h.log.DebugContext(ctx, "no baseline found", "project", input.Name)
		} else {
			h.log.WarnContext(ctx, "baseline unavailable", "project", input.Name, "error", err)
		}
		return ProjectBaseline{ProjectName: input.Name}
	}
	if own.Standing().IsEmpty() {
		h.log.DebugContext(ctx, "no baseline found", "project", input.Name)
		return ProjectBaseline{ProjectName: input.Name}
	}
	return ProjectBaseline{
		ProjectName:      input.Name,
		FingerprintCount: len(own.Standing().Fingerprints()),
		ArchIDs:          own.Standing().ViolationIDs(),
		HasPrevious:      true,
		Source:           "local",
	}
}
