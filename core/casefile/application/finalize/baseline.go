package finalize

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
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

func (h *Handler) loadReference(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, defaultBranch casefilevo.Branch) (referenceBaseline, error) {
	found, ok, err := services.DefaultBranchBaseline(ctx, h.baselines, tenantID, projectID, defaultBranch)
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

func (ref referenceBaseline) compareViolations(ids []string) tracking.IdentifierResult {
	if !ref.found {
		return tracking.ClassifyIdentifiers(ids, nil)
	}
	return ref.baseline.CompareViolations(ids)
}

func (ref referenceBaseline) classify(findings []finding.Finding) tracking.Result {
	if !ref.found {
		return baseline.Baseline{}.Classify(findings)
	}
	return ref.baseline.Classify(findings)
}

func (ref referenceBaseline) deltaOf(measured measurements) Delta {
	classified := ref.compare(measured.fingerprints)
	previous := ref.standing().Coverage()
	var archDelta evidencedto.ViolationsDelta
	if measured.archEvaluated {
		violations := ref.compareViolations(measured.archIDs)
		archDelta = evidencedto.ViolationsDelta{
			NewCount:      violations.NewCount(),
			FixedCount:    violations.ResolvedCount(),
			ExistingCount: violations.ExistingCount(),
			NewIDs:        violations.NewIdentifiers(),
		}
	}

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

func (h *Handler) currentStanding(ctx context.Context, measured measurements, cmd Command) standing.Standing {
	fingerprints, archViolations := measured.fingerprints, measured.archViolations
	if cmd.Quick() || !measured.coverageMeasured {
		return standing.New(fingerprints, archViolations, standing.Unmeasured())
	}
	coverage, err := standing.NewCoverage(measured.coveragePercent, cmd.FileCoverage())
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
	result verdict.Result,
	current standing.Standing,
	reference referenceBaseline,
) bool {
	for attempt := 0; attempt < maxBaselineAttempts; attempt++ {
		recording, err := services.RecordBaseline(ctx, h.baselines, tenantID, projectID, branch, defaultBranch, result, current, reference.standing())
		if errors.Is(err, baseline.ErrConcurrentUpdate) {
			continue
		}
		if err != nil {
			h.log.WarnContext(ctx, "baseline not recorded", "error", err)
			return false
		}
		h.reportDefaultBranch(ctx, recording, branch, defaultBranch)
		return recording.OwnBranchSeeded()
	}
	h.log.WarnContext(ctx, "baseline kept changing concurrently, not updated", "branch", branch.String(), "attempts", maxBaselineAttempts)
	return false
}

func (h *Handler) reportDefaultBranch(ctx context.Context, recording casefilevo.BaselineRecording, from, defaultBranch casefilevo.Branch) {
	if err := recording.DefaultBranchFailure(); err != nil {
		h.log.WarnContext(ctx, "default branch baseline not seeded", "error", err)
		return
	}
	if recording.DefaultBranchSeeded() {
		h.log.InfoContext(ctx, "seeded default branch baseline from feature branch analysis",
			"branch", from.String(), "defaultBranch", defaultBranch.String())
	}
}
