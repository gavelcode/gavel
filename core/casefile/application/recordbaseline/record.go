package recordbaseline

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func (h *Handler) record(
	ctx context.Context,
	caseFile casefileagg.CaseFile,
	branch, defaultBranch casefilevo.Branch,
	judged verdict.Result,
	current, reference standing.Standing,
) (recording, error) {
	own, err := h.baselines.FindByBranch(ctx, caseFile.TenantID(), caseFile.ProjectID(), branch)
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		return h.startBaselines(ctx, caseFile, branch, defaultBranch, judged, current, reference)
	}
	if err != nil {
		return recording{}, fmt.Errorf("load baseline of %s: %w", branch, err)
	}
	own.ApplyVerdict(judged, current, caseFile.CommitSeenAt())
	if err := h.baselines.Save(ctx, own); err != nil {
		return recording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	return recording{}, nil
}

func (h *Handler) startBaselines(
	ctx context.Context,
	caseFile casefileagg.CaseFile,
	branch, defaultBranch casefilevo.Branch,
	judged verdict.Result,
	current, reference standing.Standing,
) (recording, error) {
	started, err := baseline.OfFirstRun(caseFile.TenantID(), caseFile.ProjectID(), branch, defaultBranch, judged, current, reference, caseFile.CommitSeenAt())
	if err != nil {
		return recording{}, fmt.Errorf("start the baseline of %s: %w", branch, err)
	}
	if err := h.baselines.Save(ctx, started.Own()); err != nil {
		return recording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	fallback, startsTheDefault := started.Default()
	if !startsTheDefault {
		return recording{ownBranchSeeded: true}, nil
	}
	seeded, failure := h.saveDefaultBranchIfNone(ctx, fallback)
	return recording{ownBranchSeeded: true, defaultBranchSeeded: seeded, defaultBranchFailed: failure}, nil
}

func (h *Handler) saveDefaultBranchIfNone(ctx context.Context, fallback baseline.Baseline) (bool, error) {
	_, err := h.baselines.FindByBranch(ctx, fallback.TenantID(), fallback.ProjectID(), fallback.Branch())
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		return false, fmt.Errorf("load baseline of %s: %w", fallback.Branch(), err)
	}
	err = h.baselines.Save(ctx, fallback)
	if errors.Is(err, baseline.ErrConcurrentUpdate) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("save baseline of %s: %w", fallback.Branch(), err)
	}
	return true, nil
}

func (h *Handler) reportDefaultBranch(ctx context.Context, seeded recording, from, defaultBranch casefilevo.Branch) {
	if err := seeded.defaultBranchFailed; err != nil {
		h.log.WarnContext(ctx, "default branch baseline not seeded", "error", err)
		return
	}
	if seeded.defaultBranchSeeded {
		h.log.InfoContext(ctx, "seeded default branch baseline from feature branch analysis",
			"branch", from.String(), "defaultBranch", defaultBranch.String())
	}
}
