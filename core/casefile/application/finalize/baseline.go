package finalize

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const maxBaselineAttempts = 3

func (h *Handler) loadReference(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, defaultBranch casefilevo.Branch) (standing.Standing, error) {
	found, ok, err := services.BaselineOf(ctx, h.baselines, tenantID, projectID, defaultBranch)
	if err != nil {
		return standing.Standing{}, fmt.Errorf("load reference baseline: %w", err)
	}
	if !ok {
		return standing.Standing{}, nil
	}
	return found.Standing(), nil
}

func deltaOf(compared comparison.Comparison, reference standing.Standing) Delta {
	fingerprints := compared.Fingerprints()
	previous := reference.Coverage()

	var previousPercent *float64
	if percent, measured := previous.Percent(); measured {
		previousPercent = &percent
	}

	delta := Delta{
		NewCount:        fingerprints.NewCount(),
		FixedCount:      fingerprints.ResolvedCount(),
		ExistingCount:   fingerprints.ExistingCount(),
		NewFingerprints: fingerprints.NewIdentifiers(),
		HasPrevious:     compared.HasPrevious(),

		PreviousCoveragePercent: previousPercent,
		PreviousFileCoverage:    toEvidenceFileCoverage(previous.Files()),
	}
	if violations, evaluated := compared.Violations(); evaluated {
		delta.NewViolationsCount = violations.NewCount()
		delta.FixedViolationsCount = violations.ResolvedCount()
		delta.ExistingViolationsCount = violations.ExistingCount()
		delta.NewViolationIDs = violations.NewIdentifiers()
		delta.HasArchPrevious = delta.NewViolationsCount > 0 || delta.FixedViolationsCount > 0 || delta.ExistingViolationsCount > 0
	}
	return delta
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

func (h *Handler) currentStanding(ctx context.Context, observed standing.Standing, cmd Command) standing.Standing {
	percent, measured := observed.Coverage().Percent()
	measured = measured || len(cmd.FileCoverage()) > 0
	if _, gap := cmd.circumstances().CoverageGap(); cmd.Quick() || gap || !measured {
		return standing.New(observed.Fingerprints(), observed.Violations(), standing.Unmeasured())
	}
	coverage, err := standing.NewCoverage(percent, cmd.FileCoverage())
	if err != nil {
		h.log.WarnContext(ctx, "coverage not recorded in the baseline", "error", err)
		return standing.New(observed.Fingerprints(), observed.Violations(), standing.Unmeasured())
	}
	return standing.New(observed.Fingerprints(), observed.Violations(), coverage)
}

func (h *Handler) recordBaseline(
	ctx context.Context,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
	result verdict.Result,
	current standing.Standing,
	reference standing.Standing,
) bool {
	for attempt := 0; attempt < maxBaselineAttempts; attempt++ {
		recording, err := services.RecordBaseline(ctx, h.baselines, tenantID, projectID, branch, defaultBranch, result, current, reference)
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
