package createcasefile_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var errPolicyNotFound = failure.New("judging policy not found", failure.NotFound)

type fakePolicies struct {
	mu    sync.Mutex
	store map[string]judgingpolicy.Policy
	err   error
}

func newFakePolicies() *fakePolicies {
	return &fakePolicies{store: make(map[string]judgingpolicy.Policy)}
}

func (f *fakePolicies) seed(t *testing.T, projectID projectvo.ProjectID) {
	t.Helper()
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	policy, err := judgingpolicy.New(branch, qualitygate.Gate{})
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
		return judgingpolicy.Policy{}, errPolicyNotFound
	}
	return policy, nil
}
