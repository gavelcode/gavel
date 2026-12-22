package judge_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var errNotFound = errors.New("not found")

type fakeCaseFileRepo struct {
	mu        sync.Mutex
	store     map[string]casefileagg.CaseFile
	findErr   error
	saveErr   error
	saveCalls int
}

func newFakeCaseFileRepo() *fakeCaseFileRepo {
	return &fakeCaseFileRepo{store: make(map[string]casefileagg.CaseFile)}
}

func (r *fakeCaseFileRepo) seed(caseFile casefileagg.CaseFile) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[caseFile.ID().String()] = caseFile
}

func (r *fakeCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, caseFileID casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.findErr != nil {
		return casefileagg.CaseFile{}, r.findErr
	}
	caseFile, ok := r.store[caseFileID.String()]
	if !ok {
		return casefileagg.CaseFile{}, errNotFound
	}
	return caseFile, nil
}

func (r *fakeCaseFileRepo) Save(_ context.Context, caseFile casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saveCalls++
	if r.saveErr != nil {
		return r.saveErr
	}
	r.store[caseFile.ID().String()] = caseFile
	return nil
}

func (r *fakeCaseFileRepo) FindLatestByBranch(_ context.Context, _ projectvo.ProjectID, _ string) (casefileagg.CaseFile, error) {
	return casefileagg.CaseFile{}, errNotFound
}

func (r *fakeCaseFileRepo) FindFingerprintIDsByBranch(_ context.Context, _ projectvo.ProjectID, _ string) ([]finding.FingerprintID, error) {
	return nil, nil
}

func (r *fakeCaseFileRepo) FindByProject(_ context.Context, _ projectvo.ProjectID) ([]casefileagg.CaseFile, error) {
	return nil, nil
}

type fakePolicies struct {
	mu    sync.Mutex
	store map[string]judgingpolicy.Policy
	err   error
}

func newFakePolicies() *fakePolicies {
	return &fakePolicies{store: make(map[string]judgingpolicy.Policy)}
}

func (f *fakePolicies) seed(t *testing.T, projectID projectvo.ProjectID, gate qualitygate.Gate) {
	t.Helper()
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	policy, err := judgingpolicy.New(branch, gate)
	require.NoError(t, err)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.store[projectID.String()] = policy
}

func (f *fakePolicies) ForProject(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID) (judgingpolicy.Policy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return judgingpolicy.Policy{}, f.err
	}
	policy, ok := f.store[projectID.String()]
	if !ok {
		return judgingpolicy.Policy{}, errNotFound
	}
	return policy, nil
}
