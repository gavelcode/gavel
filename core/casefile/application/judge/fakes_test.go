package judge_test

import (
	"context"
	"errors"
	"sync"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var errNotFound = errors.New("not found")

type fakeCaseFileRepo struct {
	mu        sync.Mutex
	store     map[string]casefileagg.CaseFile
	findErr   error
	saveErr   error
	saveCalls int
}

func newFakeCaseFileRepo() *fakeCaseFileRepo {
	return &fakeCaseFileRepo{store: make(map[string]casefileagg.CaseFile)}
}

func (r *fakeCaseFileRepo) seed(caseFile casefileagg.CaseFile) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[caseFile.ID().String()] = caseFile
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

func (r *fakeCaseFileRepo) FindLatestByBranch(_ context.Context, _ projectvo.ProjectID, _ string) (casefileagg.CaseFile, error) {
	return casefileagg.CaseFile{}, errNotFound
}

func (r *fakeCaseFileRepo) FindFingerprintIDsByBranch(_ context.Context, _ projectvo.ProjectID, _ string) ([]finding.FingerprintID, error) {
	return nil, nil
}

func (r *fakeCaseFileRepo) FindByProject(_ context.Context, _ projectvo.ProjectID) ([]casefileagg.CaseFile, error) {
	return nil, nil
}

type fakeProjectRepo struct {
	mu      sync.Mutex
	store   map[string]projectagg.Project
	findErr error
}

func newFakeProjectRepo() *fakeProjectRepo {
	return &fakeProjectRepo{store: make(map[string]projectagg.Project)}
}

func (r *fakeProjectRepo) seed(project projectagg.Project) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[project.ID().String()] = project
}

func (r *fakeProjectRepo) FindByID(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID) (projectagg.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.findErr != nil {
		return projectagg.Project{}, r.findErr
	}
	project, ok := r.store[projectID.String()]
	if !ok {
		return projectagg.Project{}, errNotFound
	}
	return project, nil
}

func (r *fakeProjectRepo) Save(_ context.Context, _ projectagg.Project) error {
	return nil
}

func (r *fakeProjectRepo) FindByName(_ context.Context, _ tenant.TenantID, _ string) (projectagg.Project, error) {
	return projectagg.Project{}, errNotFound
}

func (r *fakeProjectRepo) FindByKey(_ context.Context, _ tenant.TenantID, _ string) (projectagg.Project, error) {
	return projectagg.Project{}, errNotFound
}
