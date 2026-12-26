package gavelspacetest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Repository struct {
	*memory.GavelspaceRepository
	FindErr error
	SaveErr error

	mu           sync.Mutex
	conflictsOn  int
	saveAttempts int
	createBefore func()
}

func NewRepository() *Repository {
	return &Repository{GavelspaceRepository: memory.NewGavelspaceRepository()}
}

func (repository *Repository) ConflictOnNextSaves(count int) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	repository.conflictsOn = count
}

func (repository *Repository) CreateBeforeNextSave(tb testing.TB, tenantID tenant.TenantID, name string) {
	tb.Helper()
	repository.mu.Lock()
	defer repository.mu.Unlock()
	repository.createBefore = func() { repository.Seed(tb, tenantID, name) }
}

func (repository *Repository) SaveAttempts() int {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	return repository.saveAttempts
}

func (repository *Repository) Save(ctx context.Context, gavelspace aggregates.Gavelspace) error {
	repository.mu.Lock()
	repository.saveAttempts++
	conflict := repository.conflictsOn > 0
	if conflict {
		repository.conflictsOn--
	}
	createBefore := repository.createBefore
	repository.createBefore = nil
	repository.mu.Unlock()
	if createBefore != nil {
		createBefore()
	}
	if repository.SaveErr != nil {
		return repository.SaveErr
	}
	if conflict {
		return aggregates.ErrConcurrentUpdate
	}
	if err := repository.GavelspaceRepository.Save(ctx, gavelspace); err != nil {
		return fmt.Errorf("save gavelspace in the memory store: %w", err)
	}
	return nil
}

func (repository *Repository) FindByName(ctx context.Context, tenantID tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	if repository.FindErr != nil {
		return aggregates.Gavelspace{}, repository.FindErr
	}
	found, err := repository.GavelspaceRepository.FindByName(ctx, tenantID, name)
	if err != nil {
		return aggregates.Gavelspace{}, fmt.Errorf("find gavelspace in the memory store: %w", err)
	}
	return found, nil
}

func (repository *Repository) Seed(tb testing.TB, tenantID tenant.TenantID, name string, projects ...projectvo.ProjectID) {
	tb.Helper()
	gavelspace, err := aggregates.NewGavelspace(tenantID, ID(tb, name), time.Now().UTC())
	require.NoError(tb, err)
	_, err = gavelspace.Adopt(projects, time.Now().UTC())
	require.NoError(tb, err)
	require.NoError(tb, repository.GavelspaceRepository.Save(tb.Context(), gavelspace))
}
