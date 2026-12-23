package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func RecordBaseline(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
	startedAt time.Time,
	judged verdict.Result,
	current, reference standing.Standing,
) (casefilevo.BaselineRecording, error) {
	if !judged.AnalysisCompleted() {
		return casefilevo.BaselineRecording{}, nil
	}
	own, err := baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if errors.Is(err, baseline.ErrBaselineNotFound) {
		return seedBranch(ctx, baselines, tenantID, projectID, branch, defaultBranch, startedAt, current, reference)
	}
	if err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("load baseline of %s: %w", branch, err)
	}
	own.ApplyVerdict(judged, current, startedAt)
	if err := baselines.Save(ctx, own); err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	return casefilevo.BaselineRecording{}, nil
}

func seedBranch(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	branch, defaultBranch casefilevo.Branch,
	startedAt time.Time,
	current, reference standing.Standing,
) (casefilevo.BaselineRecording, error) {
	first := current.KeepingFindingsOf(reference).KeepingViolationsOf(reference).KeepingCoverageOf(reference)
	seed, err := baseline.SeedFromRun(tenantID, projectID, branch, first, startedAt)
	if err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("seed baseline of %s: %w", branch, err)
	}
	if err := baselines.Save(ctx, seed); err != nil {
		return casefilevo.BaselineRecording{}, fmt.Errorf("save baseline of %s: %w", branch, err)
	}
	if branch.Equal(defaultBranch) {
		return casefilevo.NewBaselineRecording(true, false, nil), nil
	}
	seeded, failure := seedDefaultBranch(ctx, baselines, tenantID, projectID, defaultBranch, startedAt, first)
	return casefilevo.NewBaselineRecording(true, seeded, failure), nil
}

func seedDefaultBranch(
	ctx context.Context,
	baselines repositories.BaselineRepository,
	tenantID tenant.TenantID,
	projectID projectvo.ProjectID,
	defaultBranch casefilevo.Branch,
	startedAt time.Time,
	first standing.Standing,
) (bool, error) {
	_, err := baselines.FindByBranch(ctx, tenantID, projectID, defaultBranch)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, baseline.ErrBaselineNotFound) {
		return false, fmt.Errorf("load baseline of %s: %w", defaultBranch, err)
	}
	seed, err := baseline.SeedFromRun(tenantID, projectID, defaultBranch, first, startedAt)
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
