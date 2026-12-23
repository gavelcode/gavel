package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var _ repositories.ProjectRepository = (*ProjectRepository)(nil)

var ErrProjectNotFound = failure.New("project not found", failure.NotFound)

type tenantProjects struct {
	byID   map[string]aggregates.Project
	byName map[string]aggregates.Project
	byKey  map[string]aggregates.Project
}

func newTenantProjects() *tenantProjects {
	return &tenantProjects{
		byID:   make(map[string]aggregates.Project),
		byName: make(map[string]aggregates.Project),
		byKey:  make(map[string]aggregates.Project),
	}
}

type ProjectRepository struct {
	mu       sync.RWMutex
	byTenant map[string]*tenantProjects
}

func NewProjectRepository() *ProjectRepository {
	return &ProjectRepository{
		byTenant: make(map[string]*tenantProjects),
	}
}

func (r *ProjectRepository) Save(_ context.Context, project aggregates.Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	tenantKey := project.TenantID().String()
	scoped := r.byTenant[tenantKey]
	if scoped == nil {
		scoped = newTenantProjects()
		r.byTenant[tenantKey] = scoped
	}
	current, exists := scoped.byID[project.ID().String()]
	if project.Version() == 0 && exists {
		return fmt.Errorf("%w: %s", aggregates.ErrConcurrentUpdate, project.ID())
	}
	if project.Version() > 0 && (!exists || current.Version() != project.Version()) {
		return fmt.Errorf("%w: %s at version %d", aggregates.ErrConcurrentUpdate, project.ID(), project.Version())
	}
	next, err := aggregates.ReconstituteProject(
		project.ID(), project.TenantID(), project.Key(), project.Name(), project.DefaultBranch(),
		project.Scope(), project.Tooling(), project.GatePolicy(), project.Policy(), project.Version()+1,
	)
	if err != nil {
		return fmt.Errorf("advance project version: %w", err)
	}
	scoped.byID[project.ID().String()] = next
	scoped.byName[project.Name()] = next
	scoped.byKey[project.Key()] = next
	return nil
}

func (r *ProjectRepository) FindByID(_ context.Context, tenantID tenant.TenantID, projectID valueobjects.ProjectID) (aggregates.Project, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if scoped := r.byTenant[tenantID.String()]; scoped != nil {
		if p, ok := scoped.byID[projectID.String()]; ok {
			return p, nil
		}
	}
	return aggregates.Project{}, fmt.Errorf("%w: %s", ErrProjectNotFound, projectID)
}

func (r *ProjectRepository) FindByName(_ context.Context, tenantID tenant.TenantID, name string) (aggregates.Project, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if scoped := r.byTenant[tenantID.String()]; scoped != nil {
		if p, ok := scoped.byName[name]; ok {
			return p, nil
		}
	}
	return aggregates.Project{}, fmt.Errorf("%w: %s", ErrProjectNotFound, name)
}

func (r *ProjectRepository) FindByKey(_ context.Context, tenantID tenant.TenantID, key string) (aggregates.Project, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if scoped := r.byTenant[tenantID.String()]; scoped != nil {
		if p, ok := scoped.byKey[key]; ok {
			return p, nil
		}
	}
	return aggregates.Project{}, fmt.Errorf("%w: %s", ErrProjectNotFound, key)
}
