package resolve_test

import (
	"context"
	"errors"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

var errNotFound = errors.New("pleading not found")

type fakePleadingRepo struct {
	mu      sync.Mutex
	store   map[string]aggregates.Pleading
	saveErr error
	findErr error
}

func newFakePleadingRepo() *fakePleadingRepo {
	return &fakePleadingRepo{store: make(map[string]aggregates.Pleading)}
}

func (r *fakePleadingRepo) seed(pleading aggregates.Pleading) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[pleading.ID().String()] = pleading
}

func (r *fakePleadingRepo) Save(_ context.Context, pleading aggregates.Pleading) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saveErr != nil {
		return r.saveErr
	}
	r.store[pleading.ID().String()] = pleading
	return nil
}

func (r *fakePleadingRepo) FindByID(_ context.Context, _ tenant.TenantID, pleadingID valueobjects.PleadingID) (aggregates.Pleading, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.findErr != nil {
		return aggregates.Pleading{}, r.findErr
	}
	pleading, ok := r.store[pleadingID.String()]
	if !ok {
		return aggregates.Pleading{}, errNotFound
	}
	return pleading, nil
}
