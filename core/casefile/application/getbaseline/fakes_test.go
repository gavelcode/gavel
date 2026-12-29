package getbaseline_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant    = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	testProjectID = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

type fakePolicies struct {
	defaultBranch string
	former        []string
	err           error
	t             *testing.T
}

func (f *fakePolicies) ForProject(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID) (judgingpolicy.Policy, error) {
	if f.err != nil {
		return judgingpolicy.Policy{}, f.err
	}
	gate, err := qualitygate.NewGate(nil)
	require.NoError(f.t, err)
	former := make([]casefilevo.Branch, 0, len(f.former))
	for _, name := range f.former {
		former = append(former, casefiletest.Branch(f.t, name))
	}
	policy, err := judgingpolicy.New(casefiletest.Branch(f.t, f.defaultBranch), gate, judgingpolicy.WithFormerDefaultBranches(former))
	require.NoError(f.t, err)
	return policy, nil
}

type fakeProjects struct {
	id    projectvo.ProjectID
	err   error
	asked []string
}

func (f *fakeProjects) IDOf(_ context.Context, _ tenant.TenantID, key projectvo.Key) (projectvo.ProjectID, error) {
	f.asked = append(f.asked, key.String())
	return f.id, f.err
}

type fakeCheck struct {
	err     error
	asked   []string
	project string
}

func (f *fakeCheck) Execute(_ context.Context, query checkgavelspace.Query) error {
	f.asked = append(f.asked, query.Gavelspace())
	f.project = query.ProjectID().String()
	return f.err
}
