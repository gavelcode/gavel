package v1integration

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type keyIndexedProjects struct {
	*memproject.ProjectRepository
	mu       sync.Mutex
	idsByKey map[string]valueobjects.ProjectID
}

func newKeyIndexedProjects() *keyIndexedProjects {
	return &keyIndexedProjects{
		ProjectRepository: memproject.NewProjectRepository(),
		idsByKey:          make(map[string]valueobjects.ProjectID),
	}
}

func (r *keyIndexedProjects) Save(ctx context.Context, project aggregates.Project) error {
	if err := r.ProjectRepository.Save(ctx, project); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.idsByKey[project.Key()] = project.ID()
	return nil
}

type noAnalyses struct{}

func (noAnalyses) OfProjects(context.Context, tenant.TenantID, []string) (map[string]latestanalysis.Analysis, error) {
	return map[string]latestanalysis.Analysis{}, nil
}

func (r *keyIndexedProjects) FindByKey(ctx context.Context, tenantID tenant.TenantID, key string) (aggregates.Project, error) {
	r.mu.Lock()
	id, ok := r.idsByKey[key]
	r.mu.Unlock()
	if !ok {
		return aggregates.Project{}, fmt.Errorf("%w: %s", memproject.ErrProjectNotFound, key)
	}
	return r.FindByID(ctx, tenantID, id)
}
