package projecttest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
	"github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type GavelspaceRepository struct {
	*memory.GavelspaceRepository
	FindErr error
	SaveErr error

	mu           sync.Mutex
	conflictsOn  int
	saveAttempts int
	createBefore func()
}

func NewGavelspaceRepository() *GavelspaceRepository {
	return &GavelspaceRepository{GavelspaceRepository: memory.NewGavelspaceRepository()}
}

func (repository *GavelspaceRepository) ConflictOnNextSaves(count int) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	repository.conflictsOn = count
}

func (repository *GavelspaceRepository) CreateBeforeNextSave(tb testing.TB, tenantID tenant.TenantID, name string) {
	tb.Helper()
	repository.mu.Lock()
	defer repository.mu.Unlock()
	repository.createBefore = func() { repository.Seed(tb, tenantID, name) }
}

func (repository *GavelspaceRepository) SaveAttempts() int {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	return repository.saveAttempts
}

func (repository *GavelspaceRepository) Save(ctx context.Context, gavelspace gavelspaceagg.Gavelspace) error {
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
		return gavelspaceagg.ErrConcurrentUpdate
	}
	if err := repository.GavelspaceRepository.Save(ctx, gavelspace); err != nil {
		return fmt.Errorf("save gavelspace in the memory store: %w", err)
	}
	return nil
}

func (repository *GavelspaceRepository) FindByName(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) (gavelspaceagg.Gavelspace, error) {
	if repository.FindErr != nil {
		return gavelspaceagg.Gavelspace{}, repository.FindErr
	}
	found, err := repository.GavelspaceRepository.FindByName(ctx, tenantID, name)
	if err != nil {
		return gavelspaceagg.Gavelspace{}, fmt.Errorf("find gavelspace in the memory store: %w", err)
	}
	return found, nil
}

func (repository *GavelspaceRepository) Seed(tb testing.TB, tenantID tenant.TenantID, name string, projects ...projectvo.ProjectID) {
	tb.Helper()
	gavelspace, err := gavelspaceagg.NewGavelspace(tenantID, GavelspaceID(tb, name), time.Now().UTC())
	require.NoError(tb, err)
	_, err = gavelspace.Adopt(projects, time.Now().UTC())
	require.NoError(tb, err)
	require.NoError(tb, repository.GavelspaceRepository.Save(tb.Context(), gavelspace))
}
