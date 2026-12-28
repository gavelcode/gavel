package updatelanguages_test

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	errNotFound = aggregates.ErrProjectNotFound
	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

type fakeProjectRepo struct {
	mu      sync.Mutex
	store   map[string]aggregates.Project
	saveErr error
	saves   int
}

func newFakeProjectRepo() *fakeProjectRepo {
	return &fakeProjectRepo{store: make(map[string]aggregates.Project)}
}

func (r *fakeProjectRepo) seed(project aggregates.Project) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[project.ID().String()] = project
}

func (r *fakeProjectRepo) FindByID(_ context.Context, _ tenant.TenantID, id valueobjects.ProjectID) (aggregates.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	project, ok := r.store[id.String()]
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
	r.saves++
	r.store[project.ID().String()] = project
	return nil
}

func (r *fakeProjectRepo) FindByKey(_ context.Context, _ tenant.TenantID, key valueobjects.Key) (aggregates.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, project := range r.store {
		if project.Key().Equal(key) {
			return project, nil
		}
	}
	return aggregates.Project{}, errNotFound
}
