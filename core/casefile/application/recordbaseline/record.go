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
) (casefilevo.BaselineRecording, error) {
	own, err := h.baselines.FindByBranch(ctx, caseFile.TenantID(), caseFile.ProjectID(), branch)
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		return h.seedBranch(ctx, caseFile, branch, defaultBranch, current.KeepingUnknownOf(reference))
	}
	if err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("load baseline of %s: %w", branch, err)
	}
	own.ApplyVerdict(judged, current, caseFile.StartedAt())
	if err := h.baselines.Save(ctx, own); err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	return casefilevo.BaselineRecording{}, nil
}

func (h *Handler) seedBranch(
	ctx context.Context,
	caseFile casefileagg.CaseFile,
	branch, defaultBranch casefilevo.Branch,
	first standing.Standing,
) (casefilevo.BaselineRecording, error) {
	seed, err := baseline.SeedFromRun(caseFile.TenantID(), caseFile.ProjectID(), branch, first, caseFile.StartedAt())
	if err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("seed baseline of %s: %w", branch, err)
	}
	if err := h.baselines.Save(ctx, seed); err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	if branch.Equal(defaultBranch) {
		return casefilevo.NewBaselineRecording(true, false, nil), nil
	}
	seeded, failure := h.seedDefaultBranch(ctx, caseFile, defaultBranch, first)
	return casefilevo.NewBaselineRecording(true, seeded, failure), nil
}

func (h *Handler) seedDefaultBranch(
	ctx context.Context,
	caseFile casefileagg.CaseFile,
	defaultBranch casefilevo.Branch,
	first standing.Standing,
) (bool, error) {
	_, err := h.baselines.FindByBranch(ctx, caseFile.TenantID(), caseFile.ProjectID(), defaultBranch)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		return false, fmt.Errorf("load baseline of %s: %w", defaultBranch, err)
	}
	seed, err := baseline.SeedFromRun(caseFile.TenantID(), caseFile.ProjectID(), defaultBranch, first, caseFile.StartedAt())
	if err != nil {
		return false, fmt.Errorf("seed baseline of %s: %w", defaultBranch, err)
	}
	err = h.baselines.Save(ctx, seed)
	if errors.Is(err, baseline.ErrConcurrentUpdate) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("save baseline of %s: %w", defaultBranch, err)
	}
	return true, nil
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
