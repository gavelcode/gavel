package casefiletest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func Branch(tb testing.TB, name string) casefilevo.Branch {
	tb.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(tb, err)
	return branch
}

func File(tb testing.TB, path string, covered, uncovered []int) standing.FileCoverage {
	tb.Helper()
	file, err := standing.NewFileCoverage(path, covered, uncovered)
	require.NoError(tb, err)
	return file
}

func Measured(tb testing.TB, percent float64, files ...standing.FileCoverage) standing.Coverage {
	tb.Helper()
	coverage, err := standing.NewCoverage(percent, files)
	require.NoError(tb, err)
	return coverage
}

func Violations(ids []string) standing.Violations {
	if ids == nil {
		return standing.UnknownViolations()
	}
	return standing.KnownViolations(ids)
}

func Findings(fingerprints []string) standing.Findings {
	if fingerprints == nil {
		return standing.UnknownFindings()
	}
	return KnownFindings(fingerprints)
}

func KnownFindings(fingerprints []string) standing.Findings {
	return FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: fingerprints})
}

func FindingsOf(bySubtype map[evidence.Subtype][]string) standing.Findings {
	findings, err := standing.KnownFindings(bySubtype)
	if err != nil {
		panic(err)
	}
	return findings
}

func Standing(fingerprints, violationIDs []string) standing.Standing {
	return standing.New(Findings(fingerprints), Violations(violationIDs), standing.Unmeasured())
}

func SeedBaseline(tb testing.TB, repo repositories.BaselineRepository, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch string, first standing.Standing) {
	tb.Helper()
	seeded, err := baseline.Seed(tenantID, projectID, Branch(tb, branch), first)
	require.NoError(tb, err)
	require.NoError(tb, repo.Save(tb.Context(), seeded))
}

func LoadBaseline(tb testing.TB, repo repositories.BaselineRepository, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch string) baseline.Baseline {
	tb.Helper()
	found, err := repo.FindByBranch(tb.Context(), tenantID, projectID, Branch(tb, branch))
	require.NoError(tb, err)
	return found
}

func HasBaseline(tb testing.TB, repo repositories.BaselineRepository, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch string) bool {
	tb.Helper()
	_, err := repo.FindByBranch(tb.Context(), tenantID, projectID, Branch(tb, branch))
	return err == nil
}

type Baselines struct {
	*memory.BaselineRepository
	FindErr      error
	SaveErr      error
	StageErr     error
	ConflictsOn  map[string]int
	SaveAttempts map[string]int
	StageCalls   map[string]int
}

func NewBaselines() *Baselines {
	return &Baselines{
		BaselineRepository: memory.NewBaselineRepository(),
		ConflictsOn:        make(map[string]int),
		SaveAttempts:       make(map[string]int),
		StageCalls:         make(map[string]int),
	}
}

func (baselines *Baselines) Stage(ctx context.Context, staged baseline.Baseline) error {
	baselines.StageCalls[staged.Branch().String()]++
	if baselines.StageErr != nil {
		return baselines.StageErr
	}
	if err := baselines.BaselineRepository.Stage(ctx, staged); err != nil {
		return fmt.Errorf("stage baseline: %w", err)
	}
	return nil
}

func (baselines *Baselines) Save(ctx context.Context, toSave baseline.Baseline) error {
	branch := toSave.Branch().String()
	baselines.SaveAttempts[branch]++
	if baselines.SaveErr != nil {
		return baselines.SaveErr
	}
	if baselines.ConflictsOn[branch] > 0 {
		baselines.ConflictsOn[branch]--
		return baseline.ErrConcurrentUpdate
	}
	if err := baselines.BaselineRepository.Save(ctx, toSave); err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	return nil
}

func (baselines *Baselines) FindByBranch(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	if baselines.FindErr != nil {
		return baseline.Baseline{}, baselines.FindErr
	}
	found, err := baselines.BaselineRepository.FindByBranch(ctx, tenantID, projectID, branch)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("find baseline: %w", err)
	}
	return found, nil
}

func AbandonedUntil(tb testing.TB, moment time.Time) casefilevo.AbandonmentDeadline {
	tb.Helper()
	deadline, err := casefilevo.NewAbandonmentDeadline(moment.Add(casefilevo.AbandonedAfter))
	require.NoError(tb, err)
	return deadline
}
