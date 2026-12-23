package memory

import (
	"context"
	"fmt"
	"sync"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var _ casefilerepo.CaseFileRepository = (*CaseFileRepository)(nil)

var ErrCaseFileNotFound = failure.New("case file not found", failure.NotFound)

type CaseFileRepository struct {
	mu   sync.RWMutex
	byID map[string]casefileagg.CaseFile
}

func NewCaseFileRepository() *CaseFileRepository {
	return &CaseFileRepository{
		byID: make(map[string]casefileagg.CaseFile),
	}
}

func (r *CaseFileRepository) Save(_ context.Context, caseFile casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := caseFile.ID().String()
	r.byID[id] = caseFile
	return nil
}

func (r *CaseFileRepository) FindByID(_ context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cf, ok := r.byID[caseFileID.String()]
	if !ok || !cf.TenantID().Equal(tenantID) {
		return casefileagg.CaseFile{}, fmt.Errorf("%w: %s", ErrCaseFileNotFound, caseFileID)
	}
	return cf, nil
}
