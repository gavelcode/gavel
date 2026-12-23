package finalize

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const maxBaselineAttempts = 3

type referenceBaseline struct {
	found    bool
	baseline baseline.Baseline
}

func (h *Handler) loadReference(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch, defaultBranch casefilevo.Branch) (referenceBaseline, error) {
	found, ok, err := services.ReferenceBaseline(ctx, h.baselines, tenantID, projectID, branch, defaultBranch)
	if err != nil {
		return referenceBaseline{}, fmt.Errorf("load reference baseline: %w", err)
	}
	return referenceBaseline{found: ok, baseline: found}, nil
}

func (ref referenceBaseline) standing() standing.Standing {
	if !ref.found {
		return standing.Standing{}
	}
	return ref.baseline.Standing()
}

func (ref referenceBaseline) hasPrevious() bool {
	return ref.found && !ref.baseline.Standing().IsEmpty()
}

func (ref referenceBaseline) compare(fingerprints []string) tracking.IdentifierResult {
	if !ref.found {
		return tracking.ClassifyIdentifiers(fingerprints, nil)
	}
	return ref.baseline.Compare(fingerprints)
}

func (ref referenceBaseline) deltaOf(fingerprints []string, archDelta ArchDeltaInput) Delta {
	classified := ref.compare(fingerprints)
	previous := ref.standing().Coverage()

	var previousPercent *float64
	if percent, measured := previous.Percent(); measured {
		previousPercent = &percent
	}

	return Delta{
		NewCount:        classified.NewCount(),
		FixedCount:      classified.ResolvedCount(),
		ExistingCount:   classified.ExistingCount(),
		NewFingerprints: classified.NewIdentifiers(),
		HasPrevious:     ref.hasPrevious(),

		PreviousCoveragePercent: previousPercent,
		PreviousFileCoverage:    toEvidenceFileCoverage(previous.Files()),

		NewViolationsCount:      archDelta.NewCount,
		FixedViolationsCount:    archDelta.FixedCount,
		ExistingViolationsCount: archDelta.ExistingCount,
		NewViolationIDs:         archDelta.NewIDs,
		HasArchPrevious:         archDelta.NewCount > 0 || archDelta.FixedCount > 0 || archDelta.ExistingCount > 0,
	}
}

func toEvidenceFileCoverage(files []standing.FileCoverage) []evidencedto.FileCoverage {
	if len(files) == 0 {
		return nil
	}
	out := make([]evidencedto.FileCoverage, 0, len(files))
	for _, file := range files {
		out = append(out, evidencedto.FileCoverage{
			FilePath:  file.Path(),
			Covered:   file.Covered(),
			Uncovered: file.Uncovered(),
		})
	}
	return out
}

func (h *Handler) currentStanding(ctx context.Context, fingerprints []string, archViolations standing.Violations, quick, coverageMeasured bool, coveragePercent float64, files []standing.FileCoverage) standing.Standing {
	if quick || !coverageMeasured {
		return standing.New(fingerprints, archViolations, standing.Unmeasured())
	}
	coverage, err := standing.NewCoverage(coveragePercent, files)
	if err != nil {
		h.log.WarnContext(ctx, "coverage not recorded in the baseline", "error", err)
		return standing.New(fingerprints, archViolations, standing.Unmeasured())
	}
	return standing.New(fingerprints, archViolations, coverage)
}

func (h *Handler) recordBaseline(
	ctx context.Context,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
	outcomeValue string,
	current standing.Standing,
	reference referenceBaseline,
) bool {
	outcome, err := verdict.NewOutcome(outcomeValue)
	if err != nil {
		return false
	}
	for attempt := 0; attempt < maxBaselineAttempts; attempt++ {
		own, err := h.baselines.FindByBranch(ctx, tenantID, projectID, branch)
		if errors.Is(err, baseline.ErrBaselineNotFound) {
			seeded, retry := h.seedBaseline(ctx, tenantID, projectID, branch, defaultBranch, current, reference)
			if retry {
				continue
			}
			return seeded
		}
		if err != nil {
			h.log.WarnContext(ctx, "failed to load baseline", "error", err)
			return false
		}
		own.ApplyVerdict(outcome, current)
		err = h.baselines.Save(ctx, own)
		if errors.Is(err, baseline.ErrConcurrentUpdate) {
			continue
		}
		if err != nil {
			h.log.WarnContext(ctx, "failed to save baseline", "error", err)
		}
		return false
	}
	h.log.WarnContext(ctx, "baseline kept changing concurrently, not updated", "branch", branch.String(), "attempts", maxBaselineAttempts)
	return false
}

func (h *Handler) seedBaseline(
	ctx context.Context,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
	current standing.Standing,
	reference referenceBaseline,
) (seeded, retry bool) {
	first := current.KeepingViolationsOf(reference.standing()).KeepingCoverageOf(reference.standing())
	seed, err := baseline.Seed(tenantID, projectID, branch, first)
	if err != nil {
		h.log.WarnContext(ctx, "failed to save baseline", "error", err)
		return false, false
	}
	err = h.baselines.Save(ctx, seed)
	if errors.Is(err, baseline.ErrConcurrentUpdate) {
		return false, true
	}
	if err != nil {
		h.log.WarnContext(ctx, "failed to save baseline", "error", err)
		return false, false
	}
	if !branch.Equal(defaultBranch) {
		h.seedDefaultBranch(ctx, tenantID, projectID, defaultBranch, first, branch)
	}
	return true, false
}

func (h *Handler) seedDefaultBranch(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, defaultBranch casefilevo.Branch, first standing.Standing, from casefilevo.Branch) {
	_, err := h.baselines.FindByBranch(ctx, tenantID, projectID, defaultBranch)
	if err == nil {
		return
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		h.log.WarnContext(ctx, "failed to load default branch baseline", "error", err)
		return
	}
	seed, err := baseline.Seed(tenantID, projectID, defaultBranch, first)
	if err != nil {
		h.log.WarnContext(ctx, "failed to save baseline", "error", err)
		return
	}
	err = h.baselines.Save(ctx, seed)
	if errors.Is(err, baseline.ErrConcurrentUpdate) {
		return
	}
	if err != nil {
		h.log.WarnContext(ctx, "failed to save baseline", "error", err)
		return
	}
	h.log.InfoContext(ctx, "seeded default branch baseline from feature branch analysis",
		"branch", from.String(), "defaultBranch", defaultBranch.String())
}
