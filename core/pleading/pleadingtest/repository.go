package pleadingtest

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	"github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Repository struct {
	*memory.PleadingRepository
	FindErr error
	SaveErr error

	mu           sync.Mutex
	conflictsOn  int
	saveAttempts int
	beforeSave   func()
}

func NewRepository() *Repository {
	return &Repository{PleadingRepository: memory.NewPleadingRepository()}
}

func (repository *Repository) ConflictOnNextSaves(count int) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	repository.conflictsOn = count
}

func (repository *Repository) BeforeNextSave(action func()) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	repository.beforeSave = action
}

func (repository *Repository) SaveAttempts() int {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	return repository.saveAttempts
}

func (repository *Repository) Save(ctx context.Context, pleading pleadingagg.Pleading) error {
	repository.mu.Lock()
	repository.saveAttempts++
	conflict := repository.conflictsOn > 0
	if conflict {
		repository.conflictsOn--
	}
	before := repository.beforeSave
	repository.beforeSave = nil
	repository.mu.Unlock()
	if before != nil {
		before()
	}
	if repository.SaveErr != nil {
		return repository.SaveErr
	}
	if conflict {
		return pleadingagg.ErrConcurrentUpdate
	}
	if err := repository.PleadingRepository.Save(ctx, pleading); err != nil {
		return fmt.Errorf("save pleading in the memory store: %w", err)
	}
	return nil
}

func (repository *Repository) FindByNumber(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, number pleadingvo.Number) (pleadingagg.Pleading, error) {
	if repository.FindErr != nil {
		return pleadingagg.Pleading{}, repository.FindErr
	}
	found, err := repository.PleadingRepository.FindByNumber(ctx, tenantID, projectID, number)
	if err != nil {
		return pleadingagg.Pleading{}, fmt.Errorf("find pleading in the memory store: %w", err)
	}
	return found, nil
}
