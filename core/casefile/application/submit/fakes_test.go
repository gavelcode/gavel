package submit_test

import (
	"context"
	"errors"
	"sync"
	"time"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var errNotFound = errors.New("not found")

type fakeCaseFileRepo struct {
	mu    sync.Mutex
	store map[string]casefileagg.CaseFile
}

func newFakeCaseFileRepo() *fakeCaseFileRepo {
	return &fakeCaseFileRepo{store: make(map[string]casefileagg.CaseFile)}
}

func (r *fakeCaseFileRepo) Save(_ context.Context, cf casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[cf.ID().String()] = cf
	return nil
}

func (r *fakeCaseFileRepo) DeleteAbandonedRuns(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.AbandonmentDeadline) error {
	return nil
}

func (r *fakeCaseFileRepo) CommitSeenAt(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.CommitSHA, _ casefilevo.Branch) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (r *fakeCaseFileRepo) ReplaceEarlierRuns(_ context.Context, _ casefileagg.CaseFile) error {
	return nil
}

func (r *fakeCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, id casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cf, ok := r.store[id.String()]
	if !ok {
		return casefileagg.CaseFile{}, errNotFound
	}
	return cf, nil
}
