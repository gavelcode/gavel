package api_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

var (
	errFake     = errors.New("fake error")
	errNotFound = failure.New("not found", failure.NotFound)
)

type fakeListFinder struct {
	items []projectlist.ProjectSummary
	total int
	err   error
}

func (f *fakeListFinder) List(_ context.Context, _ tenant.TenantID, _, _ int) ([]projectlist.ProjectSummary, int, error) {
	return f.items, f.total, f.err
}

type fakeGetByKeyFinder struct {
	detail   *projectgetbykey.ProjectDetail
	err      error
	getCalls int
}

func (f *fakeGetByKeyFinder) GetByKey(_ context.Context, _ tenant.TenantID, _ string) (*projectgetbykey.ProjectDetail, error) {
	f.getCalls++
	return f.detail, f.err
}

func (f *fakeGetByKeyFinder) IDOf(_ context.Context, _ tenant.TenantID, _ string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if f.detail == nil {
		return "", nil
	}
	return f.detail.ID, nil
}

var answeredFindings = 42

type uniformAnalyses struct{}

func (uniformAnalyses) OfProjects(_ context.Context, _ tenant.TenantID, followed []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	analyses := make(map[string]latestanalysis.Analysis, len(followed))
	for _, pair := range followed {
		analyses[pair.ProjectID] = latestanalysis.Analysis{
			Verdict:        "pass",
			JudgedByGate:   true,
			TotalFindings:  &answeredFindings,
			SeverityCounts: map[string]int{"error": 10, "warning": 32},
		}
	}
	return analyses, nil
}

type formerBranchAnalyses struct{}

func (formerBranchAnalyses) OfProjects(ctx context.Context, tenantID tenant.TenantID, followed []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	analyses, err := uniformAnalyses{}.OfProjects(ctx, tenantID, followed)
	for id, analysis := range analyses {
		analysis.Branch, analysis.StandsIn = "master", true
		analyses[id] = analysis
	}
	return analyses, err
}

func testProjectDetail() *projectgetbykey.ProjectDetail {
	return &projectgetbykey.ProjectDetail{
		ID:            "00000000-0000-0000-0000-000000000001",
		Key:           "core",
		Name:          "Core Module",
		DefaultBranch: "main",
		CreatedAt:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		TargetPattern: "//core/...",
		Languages:     []string{"go"},
		QualityGateRules: []projectgetbykey.QualityGateRuleView{
			{Subtype: "code_quality", StrategyType: "zero_tolerance"},
		},
	}
}

func testProjectSummary() projectlist.ProjectSummary {
	return projectlist.ProjectSummary{
		ID:            "00000000-0000-0000-0000-000000000001",
		Key:           "core",
		Name:          "Core Module",
		DefaultBranch: "main",
		CreatedAt:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func detailWithID(id string) *projectgetbykey.ProjectDetail {
	detail := testProjectDetail()
	detail.ID = id
	return detail
}

type conflictRepo struct {
	inner *memproject.ProjectRepository
}

func newConflictRepo() *conflictRepo {
	return &conflictRepo{inner: memproject.NewProjectRepository()}
}

func (r *conflictRepo) Save(_ context.Context, _ projectagg.Project) error {
	return failure.New("project key already exists", failure.Conflict)
}

func (r *conflictRepo) FindByID(ctx context.Context, tenantID tenant.TenantID, id valueobjects.ProjectID) (projectagg.Project, error) {
	project, err := r.inner.FindByID(ctx, tenantID, id)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("find project by id: %w", err)
	}
	return project, nil
}

func (r *conflictRepo) FindByKey(ctx context.Context, tenantID tenant.TenantID, key valueobjects.Key) (projectagg.Project, error) {
	project, err := r.inner.FindByKey(ctx, tenantID, key)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("find project by key: %w", err)
	}
	return project, nil
}

type staleRepo struct {
	*memproject.ProjectRepository
}

func (r *staleRepo) Save(_ context.Context, _ projectagg.Project) error {
	return projectagg.ErrConcurrentUpdate
}

const testTenant = "22222222-2222-2222-2222-222222222222"

func authContext() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{TenantID: testTenant})
}
