package submit_test

import (
	"context"
	"errors"
	"sync"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var errNotFound = errors.New("not found")

type fakeCaseFileRepo struct {
	mu    sync.Mutex
	store map[string]casefileagg.CaseFile
	fpErr error
}

func newFakeCaseFileRepo() *fakeCaseFileRepo {
	return &fakeCaseFileRepo{store: make(map[string]casefileagg.CaseFile)}
}

func (r *fakeCaseFileRepo) Save(_ context.Context, cf casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[cf.ID().String()] = cf
	return nil
}

func (r *fakeCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, id casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cf, ok := r.store[id.String()]
	if !ok {
		return casefileagg.CaseFile{}, errNotFound
	}
	return cf, nil
}

func (r *fakeCaseFileRepo) FindLatestByBranch(_ context.Context, _ projectvo.ProjectID, _ string) (casefileagg.CaseFile, error) {
	return casefileagg.CaseFile{}, errNotFound
}

func (r *fakeCaseFileRepo) FindByProject(_ context.Context, _ projectvo.ProjectID) ([]casefileagg.CaseFile, error) {
	return nil, nil
}

func (r *fakeCaseFileRepo) FindFingerprintIDsByBranch(_ context.Context, _ projectvo.ProjectID, _ string) ([]finding.FingerprintID, error) {
	if r.fpErr != nil {
		return nil, r.fpErr
	}
	return nil, nil
}

type fakeProjectRepo struct {
	mu    sync.Mutex
	store map[string]projectagg.Project
	saved []projectagg.Project
}

func newFakeProjectRepo() *fakeProjectRepo {
	return &fakeProjectRepo{store: make(map[string]projectagg.Project)}
}

func (r *fakeProjectRepo) seed(p projectagg.Project) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[p.ID().String()] = p
}

func (r *fakeProjectRepo) Save(_ context.Context, p projectagg.Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[p.ID().String()] = p
	r.saved = append(r.saved, p)
	return nil
}

func (r *fakeProjectRepo) FindByID(_ context.Context, _ tenant.TenantID, id projectvo.ProjectID) (projectagg.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.store[id.String()]
	if !ok {
		return projectagg.Project{}, errNotFound
	}
	return p, nil
}

func (r *fakeProjectRepo) FindByName(_ context.Context, _ tenant.TenantID, _ string) (projectagg.Project, error) {
	return projectagg.Project{}, errNotFound
}

func (r *fakeProjectRepo) FindByKey(_ context.Context, _ tenant.TenantID, _ string) (projectagg.Project, error) {
	return projectagg.Project{}, errNotFound
}

func (r *fakeProjectRepo) lastSaved() projectagg.Project {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.saved) == 0 {
		return projectagg.Project{}
	}
	return r.saved[len(r.saved)-1]
}
