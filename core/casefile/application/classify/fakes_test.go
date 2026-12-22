package classify_test

import (
	"context"
	"errors"
	"sync"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var errNotFound = errors.New("not found")

type fakeCaseFileRepo struct {
	mu              sync.Mutex
	fingerprints    map[string][]finding.FingerprintID
	fingerprintsErr error
}

func newFakeCaseFileRepo() *fakeCaseFileRepo {
	return &fakeCaseFileRepo{fingerprints: make(map[string][]finding.FingerprintID)}
}

func (r *fakeCaseFileRepo) seedFingerprints(projectID projectvo.ProjectID, branch string, fps []finding.FingerprintID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fingerprints[projectID.String()+"|"+branch] = fps
}

func (r *fakeCaseFileRepo) FindFingerprintIDsByBranch(_ context.Context, projectID projectvo.ProjectID, branch string) ([]finding.FingerprintID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fingerprintsErr != nil {
		return nil, r.fingerprintsErr
	}
	return r.fingerprints[projectID.String()+"|"+branch], nil
}

func (r *fakeCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, _ casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	return casefileagg.CaseFile{}, errNotFound
}

func (r *fakeCaseFileRepo) FindLatestByBranch(_ context.Context, _ projectvo.ProjectID, _ string) (casefileagg.CaseFile, error) {
	return casefileagg.CaseFile{}, errNotFound
}

func (r *fakeCaseFileRepo) Save(_ context.Context, _ casefileagg.CaseFile) error {
	return nil
}

func (r *fakeCaseFileRepo) FindByProject(_ context.Context, _ projectvo.ProjectID) ([]casefileagg.CaseFile, error) {
	return nil, nil
}
