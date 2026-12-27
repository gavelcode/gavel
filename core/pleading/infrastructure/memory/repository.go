package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/repositories"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ repositories.PleadingRepository = (*PleadingRepository)(nil)

type location struct {
	tenant  string
	project string
	number  int32
}

type PleadingRepository struct {
	mu     sync.RWMutex
	stored map[location]aggregates.Pleading
}

func NewPleadingRepository() *PleadingRepository {
	return &PleadingRepository{stored: make(map[location]aggregates.Pleading)}
}

func locationOf(tenantID tenant.TenantID, projectID projectvo.ProjectID, number valueobjects.Number) location {
	return location{tenant: tenantID.String(), project: projectID.String(), number: number.Int32()}
}

func (r *PleadingRepository) Save(_ context.Context, pleading aggregates.Pleading) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	place := locationOf(pleading.TenantID(), pleading.ProjectID(), pleading.Number())
	current, exists := r.stored[place]
	if pleading.Version() == 0 && exists {
		return fmt.Errorf("%w: number %d", aggregates.ErrNumberTaken, pleading.Number().Int())
	}
	if pleading.Version() > 0 && (!exists || current.Version() != pleading.Version() || !current.ID().Equal(pleading.ID())) {
		return fmt.Errorf("%w: number %d at version %d", aggregates.ErrConcurrentUpdate, pleading.Number().Int(), pleading.Version())
	}
	stored, err := aggregates.ReconstitutePleading(pleading.ID(), pleading.TenantID(), pleading.ProjectID(), pleading.Number(),
		pleading.Proposal(), pleading.Run(), pleading.FiledAt(), pleading.AmendedAt(), pleading.Version()+1)
	if err != nil {
		return fmt.Errorf("advance pleading version: %w", err)
	}
	r.stored[place] = stored
	return nil
}

func (r *PleadingRepository) FindByNumber(_ context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, number valueobjects.Number) (aggregates.Pleading, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	found, ok := r.stored[locationOf(tenantID, projectID, number)]
	if !ok {
		return aggregates.Pleading{}, fmt.Errorf("%w: number %d", aggregates.ErrPleadingNotFound, number.Int())
	}
	return found, nil
}
