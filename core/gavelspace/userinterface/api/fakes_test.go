package api_test

import (
	"context"
	"errors"
	"time"

	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gslist "github.com/usegavel/gavel/core/gavelspace/application/list"
	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/repositories"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	errFake     = errors.New("fake error")
	errNotFound = failure.New("not found", failure.NotFound)
)

type fakeListFinder struct {
	items []gslist.GavelspaceSummary
	total int
	err   error
}

func (f *fakeListFinder) List(_ context.Context, _ tenant.TenantID, _, _ int) ([]gslist.GavelspaceSummary, int, error) {
	return f.items, f.total, f.err
}

type fakeGetFinder struct {
	detail *gsget.GavelspaceDetail
	err    error
}

func (f *fakeGetFinder) GetByName(_ context.Context, _ tenant.TenantID, _ string) (*gsget.Record, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.detail == nil {
		return &gsget.Record{}, nil
	}
	ids := make([]string, 0, len(f.detail.Projects))
	for _, project := range f.detail.Projects {
		ids = append(ids, project.ID)
	}
	return &gsget.Record{Name: f.detail.Name, ProjectIDs: ids, CreatedAt: f.detail.CreatedAt}, nil
}

func (f *fakeGetFinder) RefsOf(_ context.Context, _ tenant.TenantID, _ []string) ([]gsget.ProjectRefView, error) {
	return f.detail.Projects, nil
}

type conflictRepo struct {
	inner repositories.GavelspaceRepository
}

func (r *conflictRepo) Save(_ context.Context, _ aggregates.Gavelspace) error {
	return failure.New("gavelspace already exists", failure.Conflict)
}

func (r *conflictRepo) FindByName(ctx context.Context, tenantID tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	return r.inner.FindByName(ctx, tenantID, name)
}

func testSummary() gslist.GavelspaceSummary {
	return gslist.GavelspaceSummary{
		Name:         "gavel",
		ProjectCount: 3,
		CreatedAt:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func testDetail() *gsget.GavelspaceDetail {
	return &gsget.GavelspaceDetail{
		Name: "gavel",
		Projects: []gsget.ProjectRefView{
			{ID: "00000000-0000-0000-0000-000000000001", Key: "core", Name: "Core", DefaultBranch: "trunk", LatestVerdict: "pass"},
		},
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

const testTenant = "22222222-2222-2222-2222-222222222222"

func authContext() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{TenantID: testTenant})
}
