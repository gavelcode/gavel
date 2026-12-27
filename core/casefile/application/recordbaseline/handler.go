package recordbaseline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const (
	maxAttempts   = 20
	maxRetryPause = 50 * time.Millisecond
)

type Handler struct {
	caseFiles repositories.CaseFileRepository
	policies  services.JudgingPolicies
	baselines repositories.BaselineRepository
	log       *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(caseFiles repositories.CaseFileRepository, policies services.JudgingPolicies, baselines repositories.BaselineRepository, opts ...HandlerOption) *Handler {
	if caseFiles == nil {
		panic("recordbaseline: caseFiles repository must not be nil")
	}
	if policies == nil {
		panic("recordbaseline: policies must not be nil")
	}
	if baselines == nil {
		panic("recordbaseline: baselines repository must not be nil")
	}
	handler := &Handler{caseFiles: caseFiles, policies: policies, baselines: baselines, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID := cmd.TenantID()
	caseFileID := cmd.CaseFileID()
	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, caseFileID)
	if err != nil {
		return Result{}, fmt.Errorf("load case file: %w", err)
	}
	given, offered, err := caseFile.OfferToTheBaseline(cmd.FileCoverage())
	if err != nil {
		return Result{}, fmt.Errorf("record the baseline: %w", err)
	}
	if !offered {
		return Result{}, nil
	}
	branch := caseFile.Branch()
	policy, err := h.policies.ForProject(ctx, tenantID, caseFile.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("load project policy: %w", err)
	}
	reference, _, err := h.reference(ctx, tenantID, caseFile, policy.ReferenceBranches())
	if err != nil {
		return Result{}, err
	}

	for attempt := 0; attempt < maxAttempts; attempt++ {
		seeded, err := h.record(ctx, caseFile, branch, policy.DefaultBranch(), given, reference)
		if errors.Is(err, baseline.ErrConcurrentUpdate) {
			if err := pauseBeforeRetry(ctx); err != nil {
				return Result{}, err
			}
			continue
		}
		if err != nil {
			return Result{}, err
		}
		h.reportDefaultBranch(ctx, seeded, branch, policy.DefaultBranch())
		return Result{BaselineCreated: seeded.ownBranchSeeded && reference.IsEmpty()}, nil
	}
	return Result{}, fmt.Errorf("baseline of %s kept changing, not updated after %d attempts: %w", branch, maxAttempts, baseline.ErrConcurrentUpdate)
}

func (h *Handler) reference(ctx context.Context, tenantID tenant.TenantID, caseFile casefileagg.CaseFile, referenceBranches []casefilevo.Branch) (standing.Standing, bool, error) {
	found, ok, err := services.FirstBaselineOf(ctx, h.baselines, tenantID, caseFile.ProjectID(), referenceBranches)
	if err != nil {
		return standing.Standing{}, false, fmt.Errorf("load reference baseline: %w", err)
	}
	if !ok {
		return standing.Standing{}, false, nil
	}
	return found.Standing(), true, nil
}

func pauseBeforeRetry(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("wait to record the baseline again: %w", err)
	}
	select {
	case <-ctx.Done():
		return fmt.Errorf("wait to record the baseline again: %w", ctx.Err())
	case <-time.After(rand.N(maxRetryPause)):
		return nil
	}
}
