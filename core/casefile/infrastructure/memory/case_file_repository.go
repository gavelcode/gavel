package memory

import (
	"context"
	"fmt"
	"sync"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var _ casefilerepo.CaseFileRepository = (*CaseFileRepository)(nil)

var ErrCaseFileNotFound = failure.New("case file not found", failure.NotFound)

type CaseFileRepository struct {
	mu       sync.RWMutex
	byID     map[string]casefileagg.CaseFile
	byBranch map[branchKey][]casefileagg.CaseFile
}

func NewCaseFileRepository() *CaseFileRepository {
	return &CaseFileRepository{
		byID:     make(map[string]casefileagg.CaseFile),
		byBranch: make(map[branchKey][]casefileagg.CaseFile),
	}
}

func (r *CaseFileRepository) Save(_ context.Context, caseFile casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := caseFile.ID().String()
	r.byID[id] = caseFile

	key := branchKey{projectID: caseFile.ProjectID().String(), branch: caseFile.Branch()}
	caseFiles := r.byBranch[key]

	for i, cf := range caseFiles {
		if cf.ID().Equal(caseFile.ID()) {
			caseFiles[i] = caseFile
			r.byBranch[key] = caseFiles
			return nil
		}
	}
	r.byBranch[key] = append(caseFiles, caseFile)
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

func (r *CaseFileRepository) FindByProject(_ context.Context, projectID projectvo.ProjectID) ([]casefileagg.CaseFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []casefileagg.CaseFile
	for _, cf := range r.byID {
		if cf.ProjectID().Equal(projectID) {
			result = append(result, cf)
		}
	}
	return result, nil
}

func (r *CaseFileRepository) FindLatestByBranch(_ context.Context, projectID projectvo.ProjectID, branch string) (casefileagg.CaseFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	key := branchKey{projectID: projectID.String(), branch: branch}
	caseFiles := r.byBranch[key]
	if len(caseFiles) == 0 {
		return casefileagg.CaseFile{}, fmt.Errorf("%w: project %s branch %s", ErrCaseFileNotFound, projectID, branch)
	}

	return latestByStartedAt(caseFiles), nil
}

func latestByStartedAt(caseFiles []casefileagg.CaseFile) casefileagg.CaseFile {
	latest := caseFiles[0]
	for _, cf := range caseFiles[1:] {
		if cf.StartedAt().After(latest.StartedAt()) {
			latest = cf
		}
	}
	return latest
}
