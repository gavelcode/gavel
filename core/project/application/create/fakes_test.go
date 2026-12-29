package create_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	errNotFound = errors.New("not found")
	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

type fakeProjectRepo struct {
	mu      sync.Mutex
	store   map[string]projectagg.Project
	saveErr error
}

func newFakeProjectRepo() *fakeProjectRepo {
	return &fakeProjectRepo{store: make(map[string]projectagg.Project)}
}

func (r *fakeProjectRepo) Save(_ context.Context, project projectagg.Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saveErr != nil {
		return r.saveErr
	}
	r.store[project.ID().String()] = project
	return nil
}

func (r *fakeProjectRepo) FindByID(_ context.Context, _ tenant.TenantID, id valueobjects.ProjectID) (projectagg.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	project, ok := r.store[id.String()]
	if !ok {
		return projectagg.Project{}, errNotFound
	}
	return project, nil
}

func (r *fakeProjectRepo) FindByKey(_ context.Context, _ tenant.TenantID, key valueobjects.Key) (projectagg.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, project := range r.store {
		if project.Key().Equal(key) {
			return project, nil
		}
	}
	return projectagg.Project{}, errNotFound
}

func (r *fakeProjectRepo) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.store)
}

func (r *fakeProjectRepo) only(t *testing.T) projectagg.Project {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	require.Len(t, r.store, 1)
	for _, project := range r.store {
		return project
	}
	return projectagg.Project{}
}
