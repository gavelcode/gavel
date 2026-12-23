package memory

import (
	"context"
	"fmt"
	"sync"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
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

func (r *CaseFileRepository) Save(_ context.Context, toSave casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := toSave.ID().String()
	current, exists := r.byID[key]
	if toSave.Version() == 0 && exists {
		return casefileagg.ErrConcurrentUpdate
	}
	if toSave.Version() > 0 && (!exists || current.Version() != toSave.Version()) {
		return casefileagg.ErrConcurrentUpdate
	}
	if err := r.rejectTakenEvidence(toSave); err != nil {
		return err
	}
	next, err := advance(toSave)
	if err != nil {
		return fmt.Errorf("advance case file version: %w", err)
	}
	if toSave.Version() == 0 {
		r.dropReplacedBy(toSave)
	}
	r.byID[key] = next
	return nil
}

func (r *CaseFileRepository) rejectTakenEvidence(toSave casefileagg.CaseFile) error {
	for _, stored := range r.byID {
		if stored.ID().Equal(toSave.ID()) {
			continue
		}
		for _, held := range stored.Evidences() {
			for _, wanted := range toSave.Evidences() {
				if held.ID().Equal(wanted.ID()) {
					return fmt.Errorf("%w: %s", casefileagg.ErrEvidenceTaken, wanted.ID())
				}
			}
		}
	}
	return nil
}

func (r *CaseFileRepository) dropReplacedBy(toSave casefileagg.CaseFile) {
	for id, stored := range r.byID {
		if stored.ProjectID().Equal(toSave.ProjectID()) && stored.CommitSHA() == toSave.CommitSHA() {
			delete(r.byID, id)
		}
	}
}

func advance(toSave casefileagg.CaseFile) (casefileagg.CaseFile, error) {
	var judged *verdict.Result
	if v, ok := toSave.Verdict(); ok {
		judged = &v
	}
	next, err := casefileagg.ReconstituteCaseFile(toSave.ID(), toSave.TenantID(), toSave.ProjectID(), toSave.CommitSHA(), toSave.Branch(),
		toSave.StartedAt(), toSave.Evidences(), judged, toSave.IsFreshEvaluation(), toSave.Version()+1)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("reconstitute case file: %w", err)
	}
	return next, nil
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
