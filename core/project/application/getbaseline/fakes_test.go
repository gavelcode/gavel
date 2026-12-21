package getbaseline_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/projectview"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeProjectFinder struct {
	detail *projectview.ProjectDetail
	err    error
}

func (f *fakeProjectFinder) GetByKey(_ context.Context, _ tenant.TenantID, _ string) (*projectview.ProjectDetail, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.detail, nil
}

type fakeProjectRepo struct {
	project aggregates.Project
	err     error
}

func (f *fakeProjectRepo) Save(_ context.Context, _ aggregates.Project) error {
	return nil
}

func (f *fakeProjectRepo) FindByID(_ context.Context, _ tenant.TenantID, _ valueobjects.ProjectID) (aggregates.Project, error) {
	if f.err != nil {
		return aggregates.Project{}, f.err
	}
	return f.project, nil
}

func (f *fakeProjectRepo) FindByName(_ context.Context, _ tenant.TenantID, _ string) (aggregates.Project, error) {
	return f.project, f.err
}

func (f *fakeProjectRepo) FindByKey(_ context.Context, _ tenant.TenantID, _ string) (aggregates.Project, error) {
	return f.project, f.err
}

func seedProjectWithBaseline(t *testing.T, branch string, fingerprints, archIDs []string) aggregates.Project {
	t.Helper()
	p, err := aggregates.NewProject(testTenant, projecttest.Key(t, "core"), projecttest.Name(t, "Core"), projecttest.TargetPattern(t, "//core/..."))
	require.NoError(t, err)
	p.UpdateBaseline(branch, fingerprints, archIDs, nil, nil)
	return p
}

func seedProjectWithoutBaseline(t *testing.T) aggregates.Project {
	t.Helper()
	p, err := aggregates.NewProject(testTenant, projecttest.Key(t, "core"), projecttest.Name(t, "Core"), projecttest.TargetPattern(t, "//core/..."))
	require.NoError(t, err)
	return p
}

func projectDetail(key string, p aggregates.Project) *projectview.ProjectDetail {
	return &projectview.ProjectDetail{
		ID:            p.ID().String(),
		Key:           key,
		DefaultBranch: "main",
	}
}

func projectDetailWithBranch(key, branch string, p aggregates.Project) *projectview.ProjectDetail {
	return &projectview.ProjectDetail{
		ID:            p.ID().String(),
		Key:           key,
		DefaultBranch: branch,
	}
}
