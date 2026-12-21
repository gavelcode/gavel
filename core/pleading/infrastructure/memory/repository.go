package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/repositories"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var _ repositories.PleadingRepository = (*PleadingRepository)(nil)

var ErrPleadingNotFound = failure.New("pleading not found", failure.NotFound)

type PleadingRepository struct {
	mu       sync.RWMutex
	byTenant map[string]map[string]aggregates.Pleading
}

func NewPleadingRepository() *PleadingRepository {
	return &PleadingRepository{
		byTenant: make(map[string]map[string]aggregates.Pleading),
	}
}

func (r *PleadingRepository) Save(_ context.Context, pleading aggregates.Pleading) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	tenantKey := pleading.TenantID().String()
	if r.byTenant[tenantKey] == nil {
		r.byTenant[tenantKey] = make(map[string]aggregates.Pleading)
	}
	r.byTenant[tenantKey][pleading.ID().String()] = pleading
	return nil
}

func (r *PleadingRepository) FindByID(_ context.Context, tenantID tenant.TenantID, id valueobjects.PleadingID) (aggregates.Pleading, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.byTenant[tenantID.String()][id.String()]
	if !ok {
		return aggregates.Pleading{}, fmt.Errorf("%w: %s", ErrPleadingNotFound, id)
	}
	return p, nil
}
