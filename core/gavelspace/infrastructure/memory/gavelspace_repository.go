package memory

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/repositories"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

var _ repositories.GavelspaceRepository = (*GavelspaceRepository)(nil)

type GavelspaceRepository struct {
	mu       sync.RWMutex
	byTenant map[string]map[string]aggregates.Gavelspace
	issued   map[string]map[string]int
}

func NewGavelspaceRepository() *GavelspaceRepository {
	return &GavelspaceRepository{
		byTenant: make(map[string]map[string]aggregates.Gavelspace),
		issued:   make(map[string]map[string]int),
	}
}

func (r *GavelspaceRepository) Save(_ context.Context, gspace aggregates.Gavelspace) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	tenantKey := gspace.TenantID().String()
	name := gspace.ID().String()
	current, exists := r.byTenant[tenantKey][name]
	if gspace.Version() == 0 && exists {
		return fmt.Errorf("%w: %s", aggregates.ErrNameTaken, name)
	}
	if gspace.Version() > 0 && (!exists || current.Version() != gspace.Version()) {
		return fmt.Errorf("%w: %s at version %d", aggregates.ErrConcurrentUpdate, name, gspace.Version())
	}
	if err := r.refuseProjectsOfOthers(gspace); err != nil {
		return err
	}
	next := r.issued[tenantKey][name] + 1
	stored, err := aggregates.ReconstituteGavelspace(gspace.ID(), gspace.TenantID(), gspace.Projects(), next)
	if err != nil {
		return fmt.Errorf("advance gavelspace version: %w", err)
	}
	if r.issued[tenantKey] == nil {
		r.issued[tenantKey] = make(map[string]int)
	}
	r.issued[tenantKey][name] = next
	if r.byTenant[tenantKey] == nil {
		r.byTenant[tenantKey] = make(map[string]aggregates.Gavelspace)
	}
	r.byTenant[tenantKey][name] = stored
	return nil
}

func (r *GavelspaceRepository) refuseProjectsOfOthers(gspace aggregates.Gavelspace) error {
	tenantKey := gspace.TenantID().String()
	for _, other := range r.byTenant[tenantKey] {
		if other.ID().Equal(gspace.ID()) {
			continue
		}
		for _, project := range other.Projects() {
			if slices.ContainsFunc(gspace.Projects(), project.Equal) {
				return aggregates.NewProjectTakenError(project, other.ID())
			}
		}
	}
	return nil
}

func (r *GavelspaceRepository) FindByName(_ context.Context, tenantID tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	gspace, ok := r.byTenant[tenantID.String()][name.String()]
	if !ok {
		return aggregates.Gavelspace{}, fmt.Errorf("%w: %s", aggregates.ErrGavelspaceNotFound, name.String())
	}
	return gspace, nil
}

func (r *GavelspaceRepository) Delete(_ context.Context, tenantID tenant.TenantID, name valueobjects.GavelspaceID) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.byTenant[tenantID.String()][name.String()]; !ok {
		return fmt.Errorf("%w: %s", aggregates.ErrGavelspaceNotFound, name.String())
	}
	delete(r.byTenant[tenantID.String()], name.String())
	return nil
}
