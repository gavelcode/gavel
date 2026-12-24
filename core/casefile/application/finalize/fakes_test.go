package finalize_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

var errNotFound = errors.New("not found")

type fakeCaseFileRepo struct {
	mu      sync.Mutex
	store   map[string]casefileagg.CaseFile
	findErr error
	saveErr error

	replaceErr error
	replaced   []string
	saveCalls  int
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
	r.store[caseFile.ID().String()] = caseFile
	return nil
}

func (r *fakeCaseFileRepo) ReplaceEarlierRuns(_ context.Context, judged casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replaced = append(r.replaced, judged.ID().String())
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
		return casefileagg.CaseFile{}, errNotFound
	}
	return caseFile, nil
}

type fakeDeltaWriter struct {
	lastCaseFileID  string
	lastWritten     *finalize.Counters
	lastFingerprint map[string]bool
	calls           int
	err             error
}

func (w *fakeDeltaWriter) WriteDelta(_ context.Context, caseFileID string, counters finalize.Counters, newFingerprints map[string]bool) error {
	w.calls++
	w.lastCaseFileID = caseFileID
	c := counters
	w.lastWritten = &c
	w.lastFingerprint = newFingerprints
	return w.err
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
