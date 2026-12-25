package preparebaseline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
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
			return h.adoptRemote(ctx, tenantID, projectID, branch, input, remote), nil
		default:
			h.log.DebugContext(ctx, "the baseline on the server has no previous run", "project", input.Name)
		}
	}
	if h.serverOnly {
		if err := h.stageEmpty(ctx, tenantID, projectID, branch); err != nil {
			h.log.WarnContext(ctx, "failed to stage the empty baseline", "error", err)
		}
		return ProjectBaseline{ProjectName: input.Name}, nil
	}
	return h.useLocal(ctx, tenantID, projectID, branch, input)
}

func (h *Handler) adoptRemote(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch, input Project, remote *RemoteBaseline) ProjectBaseline {
	filed, err := standing.KnownFindings(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: remote.Fingerprints})
	if err != nil {
		h.log.WarnContext(ctx, "failed to file the server baseline", "error", err)
		return ProjectBaseline{ProjectName: input.Name}
	}
	published := standing.New(filed, remote.archViolations(), standing.Unmeasured())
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
	if lacksOwn(err) {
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
	if lacksOwn(err) {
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

func lacksOwn(err error) bool {
	return errors.Is(err, baseline.ErrBaselineNotFound) || errors.Is(err, baseline.ErrBaselineUnreadable)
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
