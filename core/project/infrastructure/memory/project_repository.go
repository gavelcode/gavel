package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ repositories.ProjectRepository = (*ProjectRepository)(nil)

type ProjectRepository struct {
	mu       sync.RWMutex
	byTenant map[string]map[string]projectagg.Project
}

func NewProjectRepository() *ProjectRepository {
	return &ProjectRepository{
		byTenant: make(map[string]map[string]projectagg.Project),
	}
}

func (r *ProjectRepository) Save(_ context.Context, project projectagg.Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	tenantKey := project.TenantID().String()
	scoped := r.byTenant[tenantKey]
	if scoped == nil {
		scoped = make(map[string]projectagg.Project)
		r.byTenant[tenantKey] = scoped
	}
	for id, other := range scoped {
		if id != project.ID().String() && other.Key() == project.Key() {
			return fmt.Errorf("%w: %s", projectagg.ErrDuplicateProjectKey, project.Key())
		}
	}
	current, exists := scoped[project.ID().String()]
	if project.Version() == 0 && exists {
		return fmt.Errorf("%w: %s", projectagg.ErrConcurrentUpdate, project.ID())
	}
	if project.Version() > 0 && (!exists || current.Version() != project.Version()) {
		return fmt.Errorf("%w: %s at version %d", projectagg.ErrConcurrentUpdate, project.ID(), project.Version())
	}
	next, err := projectagg.ReconstituteProject(
		project.ID(), project.TenantID(), project.Key(), project.Name(), project.DefaultBranch(),
		project.Pattern(), project.Languages(), project.GatePolicy(), project.GateDecided(), project.FormerDefaultBranches(), project.Version()+1,
	)
	if err != nil {
		return fmt.Errorf("advance project version: %w", err)
	}
	scoped[project.ID().String()] = next
	return nil
}

func (r *ProjectRepository) FindByID(_ context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (projectagg.Project, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if scoped := r.byTenant[tenantID.String()]; scoped != nil {
		if p, ok := scoped[projectID.String()]; ok {
			return p, nil
		}
	}
	return projectagg.Project{}, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, projectID)
}

func (r *ProjectRepository) FindByKey(_ context.Context, tenantID tenant.TenantID, key valueobjects.Key) (projectagg.Project, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, project := range r.byTenant[tenantID.String()] {
		if project.Key().Equal(key) {
			return project, nil
		}
	}
	return projectagg.Project{}, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, key)
}
