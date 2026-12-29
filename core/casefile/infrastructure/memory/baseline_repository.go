package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ casefilerepo.BaselineRepository = (*BaselineRepository)(nil)

type baselineKey struct {
	tenantID  string
	projectID string
	branch    string
}

type BaselineRepository struct {
	mu     sync.Mutex
	stored map[baselineKey]baseline.Baseline
}

func NewBaselineRepository() *BaselineRepository {
	return &BaselineRepository{stored: make(map[baselineKey]baseline.Baseline)}
}

func (r *BaselineRepository) Save(_ context.Context, toSave baseline.Baseline) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := baselineKey{tenantID: toSave.TenantID().String(), projectID: toSave.ProjectID().String(), branch: toSave.Branch().String()}
	current, exists := r.stored[key]
	if toSave.Version() == 0 && exists {
		return baseline.ErrConcurrentUpdate
	}
	if toSave.Version() > 0 && (!exists || current.Version() != toSave.Version()) {
		return baseline.ErrConcurrentUpdate
	}
	next, err := baseline.Reconstitute(toSave.TenantID(), toSave.ProjectID(), toSave.Branch(), toSave.Standing(), toSave.StandsFor(), toSave.Version()+1)
	if err != nil {
		return fmt.Errorf("advance baseline version: %w", err)
	}
	r.stored[key] = next.ForRunStartedAt(toSave.StandsForRunStartedAt())
	return nil
}

func (r *BaselineRepository) Stage(_ context.Context, staged baseline.Baseline) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := baselineKey{tenantID: staged.TenantID().String(), projectID: staged.ProjectID().String(), branch: staged.Branch().String()}
	version := 1
	if current, exists := r.stored[key]; exists {
		version = current.Version() + 1
	}
	next, err := baseline.Reconstitute(staged.TenantID(), staged.ProjectID(), staged.Branch(), staged.Standing(), staged.StandsFor(), version)
	if err != nil {
		return fmt.Errorf("stage baseline: %w", err)
	}
	r.stored[key] = next.ForRunStartedAt(staged.StandsForRunStartedAt())
	return nil
}

func (r *BaselineRepository) FindByBranch(_ context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	found, exists := r.stored[baselineKey{tenantID: tenantID.String(), projectID: projectID.String(), branch: branch.String()}]
	if !exists {
		return baseline.Baseline{}, baseline.ErrBaselineNotFound
	}
	return found, nil
}
