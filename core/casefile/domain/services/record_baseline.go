package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type BaselineRecording struct {
	ownBranchSeeded     bool
	defaultBranchSeeded bool
	defaultBranchFailed error
}

func (recording BaselineRecording) OwnBranchSeeded() bool { return recording.ownBranchSeeded }

func (recording BaselineRecording) DefaultBranchSeeded() bool { return recording.defaultBranchSeeded }

func (recording BaselineRecording) DefaultBranchFailure() error { return recording.defaultBranchFailed }

func RecordBaseline(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
	judged verdict.Result,
	current, reference standing.Standing,
) (BaselineRecording, error) {
	if !judged.AnalysisCompleted() {
		return BaselineRecording{}, nil
	}
	own, err := baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		return seedBranch(ctx, baselines, tenantID, projectID, branch, defaultBranch, current, reference)
	}
	if err != nil {
		return BaselineRecording{}, fmt.Errorf("load baseline of %s: %w", branch, err)
	}
	own.ApplyVerdict(judged, current)
	if err := baselines.Save(ctx, own); err != nil {
		return BaselineRecording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	return BaselineRecording{}, nil
}

func seedBranch(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
	current, reference standing.Standing,
) (BaselineRecording, error) {
	first := current.KeepingViolationsOf(reference).KeepingCoverageOf(reference)
	seed, err := baseline.Seed(tenantID, projectID, branch, first)
	if err != nil {
		return BaselineRecording{}, fmt.Errorf("seed baseline of %s: %w", branch, err)
	}
	if err := baselines.Save(ctx, seed); err != nil {
		return BaselineRecording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	recording := BaselineRecording{ownBranchSeeded: true}
	if branch.Equal(defaultBranch) {
		return recording, nil
	}
	recording.defaultBranchSeeded, recording.defaultBranchFailed = seedDefaultBranch(ctx, baselines, tenantID, projectID, defaultBranch, first)
	return recording, nil
}

func seedDefaultBranch(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	defaultBranch casefilevo.Branch,
	first standing.Standing,
) (bool, error) {
	_, err := baselines.FindByBranch(ctx, tenantID, projectID, defaultBranch)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		return false, fmt.Errorf("load baseline of %s: %w", defaultBranch, err)
	}
	seed, err := baseline.Seed(tenantID, projectID, defaultBranch, first)
	if err != nil {
		return false, fmt.Errorf("seed baseline of %s: %w", defaultBranch, err)
	}
	err = baselines.Save(ctx, seed)
	if errors.Is(err, baseline.ErrConcurrentUpdate) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("save baseline of %s: %w", defaultBranch, err)
	}
	return true, nil
}
