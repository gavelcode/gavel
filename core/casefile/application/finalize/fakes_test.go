package finalize_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type fakeCaseFileRepo struct {
	mu      sync.Mutex
	store   map[string]casefileagg.CaseFile
	findErr error
	saveErr error

	replaceErr      error
	replaced        []string
	vanishOnReplace bool
	vanishOnSave    bool
	saveCalls       int
}

func newFakeCaseFileRepo() *fakeCaseFileRepo {
	return &fakeCaseFileRepo{
		store: make(map[string]casefileagg.CaseFile),
	}
}

func (r *fakeCaseFileRepo) Save(_ context.Context, caseFile casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saveCalls++
	if r.saveErr != nil {
		return r.saveErr
	}
	if r.vanishOnSave {
		delete(r.store, caseFile.ID().String())
		return nil
	}
	r.store[caseFile.ID().String()] = caseFile
	return nil
}

func (r *fakeCaseFileRepo) DeleteAbandonedRuns(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.AbandonmentDeadline) error {
	return nil
}

func (r *fakeCaseFileRepo) CommitSeenAt(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.CommitSHA, _ casefilevo.Branch) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (r *fakeCaseFileRepo) ReplaceEarlierRuns(_ context.Context, judged casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, isJudged := judged.Verdict(); !isJudged {
		return fmt.Errorf("%w: only a judged run replaces the earlier ones", casefileagg.ErrNotJudged)
	}
	r.replaced = append(r.replaced, judged.ID().String())
	if r.vanishOnReplace {
		delete(r.store, judged.ID().String())
	}
	return r.replaceErr
}

func (r *fakeCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, caseFileID casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.findErr != nil {
		return casefileagg.CaseFile{}, r.findErr
	}
	caseFile, ok := r.store[caseFileID.String()]
	if !ok {
		return casefileagg.CaseFile{}, fmt.Errorf("%w: %s", casefileagg.ErrCaseFileNotFound, caseFileID)
	}
	return caseFile, nil
}

type environment struct {
	projects  *projectmemory.ProjectRepository
	baselines *casefiletest.Baselines
}

func newEnvironment() *environment {
	return &environment{
		projects:  projectmemory.NewProjectRepository(),
		baselines: casefiletest.NewBaselines(),
	}
}

func (e *environment) seed(t *testing.T, project projectagg.Project) {
	t.Helper()
	require.NoError(t, e.projects.Save(context.Background(), project))
}

func (e *environment) baseline(t *testing.T, project projectagg.Project, branch string, fingerprints, violationIDs []string, coveragePercent *float64, files []standing.FileCoverage) {
	t.Helper()
	coverage := standing.Unmeasured()
	if coveragePercent != nil {
		coverage = casefiletest.Measured(t, *coveragePercent, files...)
	}
	casefiletest.SeedBaseline(t, e.baselines, testTenant, project.ID(), branch, standing.New(casefiletest.Findings(fingerprints), casefiletest.Violations(violationIDs), coverage))
	e.baselines.SaveAttempts = make(map[string]int)
}

func (e *environment) baselineFiling(t *testing.T, project projectagg.Project, branch string, filed map[evidence.Subtype][]string) {
	t.Helper()
	casefiletest.SeedBaseline(t, e.baselines, testTenant, project.ID(), branch, standing.New(casefiletest.FindingsOf(filed), standing.UnknownViolations(), standing.Unmeasured()))
	e.baselines.SaveAttempts = make(map[string]int)
}

func (e *environment) loaded(t *testing.T, project projectagg.Project, branch string) baseline.Baseline {
	t.Helper()
	return casefiletest.LoadBaseline(t, e.baselines, testTenant, project.ID(), branch)
}

func (e *environment) saves() int {
	total := 0
	for _, attempts := range e.baselines.SaveAttempts {
		total += attempts
	}
	return total
}
