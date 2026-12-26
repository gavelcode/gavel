package removeproject_test

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

var errNotFound = errors.New("not found")

type fakeGavelspaceRepo struct {
	mu      sync.Mutex
	store   map[string]aggregates.Gavelspace
	findErr error
	saveErr error
}

func newFakeGavelspaceRepo() *fakeGavelspaceRepo {
	return &fakeGavelspaceRepo{store: make(map[string]aggregates.Gavelspace)}
}

func (r *fakeGavelspaceRepo) seed(gavelspace aggregates.Gavelspace) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[gavelspace.ID().String()] = gavelspace
}

func (r *fakeGavelspaceRepo) FindByName(_ context.Context, _ tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.findErr != nil {
		return aggregates.Gavelspace{}, r.findErr
	}
	gavelspace, ok := r.store[name.String()]
	if !ok {
		return aggregates.Gavelspace{}, errNotFound
	}
	return gavelspace, nil
}

func (r *fakeGavelspaceRepo) Save(_ context.Context, gavelspace aggregates.Gavelspace) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saveErr != nil {
		return r.saveErr
	}
	r.store[gavelspace.ID().String()] = gavelspace
	return nil
}

const testTenant = "22222222-2222-2222-2222-222222222222"

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))
