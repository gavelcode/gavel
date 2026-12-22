package getbaseline_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant    = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	testProjectID = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

type fakePolicies struct {
	defaultBranch string
	err           error
	t             *testing.T
}

func (f *fakePolicies) ForProject(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID) (judgingpolicy.Policy, error) {
	if f.err != nil {
		return judgingpolicy.Policy{}, f.err
	}
	gate, err := qualitygate.NewGate(nil)
	require.NoError(f.t, err)
	policy, err := judgingpolicy.New(casefiletest.Branch(f.t, f.defaultBranch), gate)
	require.NoError(f.t, err)
	return policy, nil
}
