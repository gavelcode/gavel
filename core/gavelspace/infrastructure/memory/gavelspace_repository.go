package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/repositories"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var _ repositories.GavelspaceRepository = (*GavelspaceRepository)(nil)

var ErrGavelspaceNotFound = failure.New("gavelspace not found", failure.NotFound)

type GavelspaceRepository struct {
	mu       sync.RWMutex
	byTenant map[string]map[string]aggregates.Gavelspace
}

func NewGavelspaceRepository() *GavelspaceRepository {
	return &GavelspaceRepository{
		byTenant: make(map[string]map[string]aggregates.Gavelspace),
	}
}

func (r *GavelspaceRepository) Save(_ context.Context, gspace aggregates.Gavelspace) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	tenantKey := gspace.TenantID().String()
	if r.byTenant[tenantKey] == nil {
		r.byTenant[tenantKey] = make(map[string]aggregates.Gavelspace)
	}
	r.byTenant[tenantKey][gspace.ID().String()] = gspace
	return nil
}

func (r *GavelspaceRepository) FindByName(_ context.Context, tenantID tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	gspace, ok := r.byTenant[tenantID.String()][name.String()]
	if !ok {
		return aggregates.Gavelspace{}, fmt.Errorf("%w: %s", ErrGavelspaceNotFound, name.String())
	}
	return gspace, nil
}
