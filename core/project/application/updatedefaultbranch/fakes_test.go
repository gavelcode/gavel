package updatedefaultbranch_test

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	errNotFound = errors.New("not found")
	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

type fakeProjectRepo struct {
	mu      sync.Mutex
	store   map[string]aggregates.Project
	findErr error
	saveErr error
}

func newFakeProjectRepo() *fakeProjectRepo {
	return &fakeProjectRepo{store: make(map[string]aggregates.Project)}
}

func (r *fakeProjectRepo) seed(project aggregates.Project) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[project.ID().String()] = project
}

func (r *fakeProjectRepo) FindByID(_ context.Context, _ tenant.TenantID, projectID valueobjects.ProjectID) (aggregates.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.findErr != nil {
		return aggregates.Project{}, r.findErr
	}
	project, ok := r.store[projectID.String()]
	if !ok {
		return aggregates.Project{}, errNotFound
	}
	return project, nil
}

func (r *fakeProjectRepo) Save(_ context.Context, project aggregates.Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saveErr != nil {
		return r.saveErr
	}
	r.store[project.ID().String()] = project
	return nil
}

func (r *fakeProjectRepo) FindByName(_ context.Context, _ tenant.TenantID, _ string) (aggregates.Project, error) {
	return aggregates.Project{}, errNotFound
}

func (r *fakeProjectRepo) FindByKey(_ context.Context, _ tenant.TenantID, _ string) (aggregates.Project, error) {
	return aggregates.Project{}, errNotFound
}
