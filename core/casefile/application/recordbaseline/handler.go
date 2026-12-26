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
	judged, isJudged := caseFile.Verdict()
	if !isJudged {
		return Result{}, fmt.Errorf("%w: judge it before recording its baseline", casefileagg.ErrNotJudged)
	}
	if caseFile.IsAbsolute() || !judged.AnalysisCompleted() || !caseFile.WhatWasSeenMayBecomeTheBaseline() {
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
	observed, err := caseFile.Observed()
	if err != nil {
		return Result{}, fmt.Errorf("observe case file: %w", err)
	}
	current := h.currentStanding(ctx, caseFile, observed, cmd)

	for attempt := 0; attempt < maxAttempts; attempt++ {
		seeded, err := h.record(ctx, caseFile, branch, policy.DefaultBranch(), judged, current, reference)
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

func (h *Handler) currentStanding(ctx context.Context, caseFile casefileagg.CaseFile, observed standing.Standing, cmd Command) standing.Standing {
	percent, measured := observed.Coverage().Percent()
	if !caseFile.CoverageMayBecomeTheBaseline() || !measured {
		return observed.WithCoverage(standing.Unmeasured())
	}
	coverage, err := standing.NewCoverage(percent, cmd.FileCoverage())
	if err != nil {
		h.log.WarnContext(ctx, "coverage not recorded in the baseline", "error", err)
		return observed.WithCoverage(standing.Unmeasured())
	}
	return observed.WithCoverage(coverage)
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
