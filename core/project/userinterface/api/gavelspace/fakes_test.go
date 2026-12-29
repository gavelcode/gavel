package gavelspace_test

import (
	"context"
	"errors"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	gsget "github.com/usegavel/gavel/core/project/application/gavelspace/get"
	gslist "github.com/usegavel/gavel/core/project/application/gavelspace/list"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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

func (f *fakeGetFinder) SummariesOrderedByName(_ context.Context, _ tenant.TenantID, _ []projectvo.ProjectID) ([]projectlist.ProjectSummary, error) {
	summaries := make([]projectlist.ProjectSummary, 0, len(f.detail.Projects))
	for _, project := range f.detail.Projects {
		summaries = append(summaries, projectlist.ProjectSummary{ID: project.ID, Key: project.Key, Name: project.Name, DefaultBranch: project.DefaultBranch})
	}
	return summaries, nil
}

func (f *fakeGetFinder) OfProjects(_ context.Context, _ tenant.TenantID, _ []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	analyses := make(map[string]latestanalysis.Analysis, len(f.detail.Projects))
	for _, project := range f.detail.Projects {
		analyses[project.ID] = latestanalysis.Analysis{Branch: project.AnalysedBranch, StandsIn: project.AnalysedBranch != "", Verdict: project.LatestVerdict, JudgedByGate: project.JudgedByGate}
	}
	return analyses, nil
}

func (f *fakeGetFinder) summaries() *getsummaries.Handler {
	return getsummaries.NewHandler(f, f)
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
			{ID: "00000000-0000-0000-0000-000000000001", Key: "core", Name: "Core", DefaultBranch: "trunk", LatestVerdict: "pass", JudgedByGate: true},
		},
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

const testTenant = "22222222-2222-2222-2222-222222222222"

func authContext() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{TenantID: testTenant})
}
