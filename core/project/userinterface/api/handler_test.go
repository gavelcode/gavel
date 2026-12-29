package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/wire"
	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/application/updatedefaultbranch"
	updatelanguages "github.com/usegavel/gavel/core/project/application/updatelanguages"
	updatequalitygate "github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
	project "github.com/usegavel/gavel/core/project/userinterface/api"
)

func newTestHandler(listFinder *fakeListFinder, getByKeyFinder *fakeGetByKeyFinder) *project.Handler {
	repo := memproject.NewProjectRepository()
	return project.New(project.Deps{
		ListProjects:               projectlist.NewHandler(listFinder, uniformAnalyses{}),
		GetProject:                 projectgetbykey.NewHandler(getByKeyFinder, uniformAnalyses{}),
		CreateProject:              projectcreate.NewHandler(repo),
		UpdateProjectLanguages:     updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate:   updatequalitygate.NewHandler(repo),
		AdoptProjectQualityGate:    adoptinitialgate.NewHandler(repo),
		UpdateProjectDefaultBranch: updatedefaultbranch.NewHandler(repo),
	})
}

func TestListProjects_ReturnsItems(t *testing.T) {
	summary := testProjectSummary()
	listFinder := &fakeListFinder{items: []projectlist.ProjectSummary{summary}, total: 1}
	handler := newTestHandler(listFinder, &fakeGetByKeyFinder{})

	resp, err := handler.ListProjects(authContext(), gen.ListProjectsRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjects200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, "core", jsonResp.Items[0].Key)
	assert.Equal(t, "Core Module", jsonResp.Items[0].Name)
	assert.Equal(t, "main", jsonResp.Items[0].DefaultBranch)
	assert.Equal(t, "pass", jsonResp.Items[0].LatestVerdict)
	require.NotNil(t, jsonResp.Items[0].TotalFindings)
	assert.Equal(t, int32(42), *jsonResp.Items[0].TotalFindings)
}

func TestListProjects_SaysWhichBranchTheAnalysisIsOfWhenItIsAFormerOne(t *testing.T) {
	listFinder := &fakeListFinder{items: []projectlist.ProjectSummary{testProjectSummary()}, total: 1}
	handler := project.New(project.Deps{ListProjects: projectlist.NewHandler(listFinder, formerBranchAnalyses{})})

	resp, err := handler.ListProjects(authContext(), gen.ListProjectsRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjects200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.NotNil(t, jsonResp.Items[0].AnalysedBranch)
	assert.Equal(t, "master", *jsonResp.Items[0].AnalysedBranch)
}

func TestListProjects_SaysNothingOfTheBranchWhenTheAnalysisIsOfTheFollowedOne(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{items: []projectlist.ProjectSummary{testProjectSummary()}, total: 1}, &fakeGetByKeyFinder{})

	resp, err := handler.ListProjects(authContext(), gen.ListProjectsRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjects200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Nil(t, jsonResp.Items[0].AnalysedBranch)
}

func TestListProjects_EmptyList(t *testing.T) {
	listFinder := &fakeListFinder{items: nil, total: 0}
	handler := newTestHandler(listFinder, &fakeGetByKeyFinder{})

	resp, err := handler.ListProjects(authContext(), gen.ListProjectsRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjects200JSONResponse)
	require.True(t, ok)
	assert.Empty(t, jsonResp.Items)
	assert.Nil(t, jsonResp.NextCursor)
}

func TestListProjects_WithPagination(t *testing.T) {
	summaries := make([]projectlist.ProjectSummary, 20)
	for idx := range summaries {
		summaries[idx] = testProjectSummary()
	}
	listFinder := &fakeListFinder{items: summaries, total: 50}
	handler := newTestHandler(listFinder, &fakeGetByKeyFinder{})

	limit := gen.Limit(20)
	resp, err := handler.ListProjects(authContext(), gen.ListProjectsRequestObject{
		Params: gen.ListProjectsParams{Limit: &limit},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjects200JSONResponse)
	require.True(t, ok)
	assert.Len(t, jsonResp.Items, 20)
	require.NotNil(t, jsonResp.NextCursor)
}

func TestGetProject_ReturnsDetail(t *testing.T) {
	detail := testProjectDetail()
	getByKeyFinder := &fakeGetByKeyFinder{detail: detail}
	handler := newTestHandler(&fakeListFinder{}, getByKeyFinder)

	resp, err := handler.GetProject(authContext(), gen.GetProjectRequestObject{Key: "core"})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetProject200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Equal(t, "core", jsonResp.Key)
	assert.Equal(t, "Core Module", jsonResp.Name)
	assert.Equal(t, "main", jsonResp.DefaultBranch)
	assert.Equal(t, "pass", jsonResp.LatestVerdict)
	require.NotNil(t, jsonResp.TotalFindings)
	assert.Equal(t, int32(42), *jsonResp.TotalFindings)
	assert.Equal(t, "//core/...", jsonResp.TargetPattern)
	assert.Equal(t, []string{"go"}, jsonResp.Languages)
	require.Len(t, jsonResp.QualityGateRules, 1)
	assert.Equal(t, "code_quality", jsonResp.QualityGateRules[0].Subtype)
	assert.Equal(t, int32(10), (*jsonResp.SeverityCounts)["error"])
}

func TestGetProject_NotFound(t *testing.T) {
	getByKeyFinder := &fakeGetByKeyFinder{err: errFake}
	handler := newTestHandler(&fakeListFinder{}, getByKeyFinder)

	resp, err := handler.GetProject(authContext(), gen.GetProjectRequestObject{Key: "missing"})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestCreateProject_Success(t *testing.T) {
	repo := memproject.NewProjectRepository()
	handler := project.New(project.Deps{
		ListProjects:             projectlist.NewHandler(&fakeListFinder{}, uniformAnalyses{}),
		GetProject:               projectgetbykey.NewHandler(&fakeGetByKeyFinder{}, uniformAnalyses{}),
		CreateProject:            projectcreate.NewHandler(repo),
		UpdateProjectLanguages:   updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate: updatequalitygate.NewHandler(repo),
	})

	tp := "//new/..."
	body := gen.CreateProjectRequest{
		Key:           "new-proj",
		Name:          "New Project",
		TargetPattern: &tp,
	}
	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: &body})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.CreateProject201JSONResponse)
	require.True(t, ok, "expected 201 JSON response, got %T", resp)
	assert.NotEmpty(t, jsonResp.ProjectId.String())
}

func TestCreateProject_NilBody(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{})

	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: nil})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateProject400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestCreateProject_InvalidKey(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{})

	body := gen.CreateProjectRequest{Key: "", Name: "Unnamed"}
	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateProject400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestCreateProject_ConflictOnDuplicate(t *testing.T) {
	repo := newConflictRepo()
	handler := project.New(project.Deps{
		ListProjects:             projectlist.NewHandler(&fakeListFinder{}, uniformAnalyses{}),
		GetProject:               projectgetbykey.NewHandler(&fakeGetByKeyFinder{}, uniformAnalyses{}),
		CreateProject:            projectcreate.NewHandler(repo),
		UpdateProjectLanguages:   updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate: updatequalitygate.NewHandler(repo),
	})

	tp := "//dup/..."
	body := gen.CreateProjectRequest{Key: "dup", Name: "Dup", TargetPattern: &tp}
	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateProject409JSONResponse)
	assert.True(t, ok, "expected 409 response, got %T", resp)
}

func TestGetProject_NotFoundReturns404(t *testing.T) {
	getByKeyFinder := &fakeGetByKeyFinder{err: errNotFound}
	handler := newTestHandler(&fakeListFinder{}, getByKeyFinder)

	resp, err := handler.GetProject(authContext(), gen.GetProjectRequestObject{Key: "missing"})

	require.NoError(t, err)
	_, ok := resp.(gen.GetProject404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestUpdateProjectQualityGate_NilBody(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{detail: testProjectDetail()})

	resp, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{
		Key:  "core",
		Body: nil,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectQualityGate400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestUpdateProjectQualityGate_NotFoundReturns404(t *testing.T) {
	getByKeyFinder := &fakeGetByKeyFinder{err: errNotFound}
	handler := newTestHandler(&fakeListFinder{}, getByKeyFinder)

	body := gen.QualityGate{Rules: []gen.QualityGateRule{}}
	resp, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{
		Key:  "missing",
		Body: &body,
	})

	require.NoError(t, err)
	notFound, ok := resp.(gen.UpdateProjectQualityGate404JSONResponse)
	require.True(t, ok, "expected 404 response, got %T", resp)
	assert.Equal(t, "project not found", notFound.Title)
}

func TestUpdateProjectQualityGate_Success(t *testing.T) {
	detail := testProjectDetail()
	repo := memproject.NewProjectRepository()
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	proj, err := projectagg.NewProject(tid, projecttest.Key(t, detail.Key), projecttest.Name(t, detail.Name), projecttest.TargetPattern(t, detail.TargetPattern), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), proj))

	finder := &fakeGetByKeyFinder{detail: detailWithID(proj.ID().String())}
	handler := project.New(project.Deps{
		ListProjects:             projectlist.NewHandler(&fakeListFinder{}, uniformAnalyses{}),
		GetProject:               projectgetbykey.NewHandler(finder, uniformAnalyses{}),
		CreateProject:            projectcreate.NewHandler(repo),
		UpdateProjectLanguages:   updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate: updatequalitygate.NewHandler(repo),
	})

	minRes := int32(1)
	body := gen.QualityGate{Rules: []gen.QualityGateRule{
		{
			Subtype: "code_quality",
			Strategy: gen.QualityGateStrategy{
				Type: "count_by_severity",
				CountBySeverity: &gen.CountBySeverityStrategy{
					MaxError:   wire.Of(int32(2)),
					MaxWarning: wire.Of(int32(7)),
					MaxNote:    wire.Of(int32(31)),
				},
			},
			MinResolved: &minRes,
		},
		{
			Subtype: "coverage",
			Strategy: gen.QualityGateStrategy{
				Type:          "min_percentage",
				MinPercentage: &gen.MinPercentageStrategy{Min: wire.Of(90.0)},
			},
		},
		{
			Subtype: "architecture",
			Strategy: gen.QualityGateStrategy{
				Type:          "max_violations",
				MaxViolations: &gen.MaxViolationsStrategy{Max: wire.Of(int32(0))},
			},
		},
	}}
	resp, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{
		Key:  "core",
		Body: &body,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectQualityGate204Response)
	assert.True(t, ok, "expected 204 response, got %T", resp)
	assert.Zero(t, finder.getCalls, "an update only needs the id of the project")
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	rules := stored.GatePolicy().Rules()
	require.Len(t, rules, 3)
	assert.Equal(t, "code_quality", rules[0].Subtype())
	assert.Equal(t, map[string]float64{
		gatepolicy.ThresholdMaxError:   2,
		gatepolicy.ThresholdMaxWarning: 7,
		gatepolicy.ThresholdMaxNote:    31,
	}, rules[0].Thresholds())
	require.NotNil(t, rules[0].MinResolved())
	assert.Equal(t, 1, *rules[0].MinResolved())
	assert.Equal(t, "coverage", rules[1].Subtype())
	assert.Equal(t, map[string]float64{gatepolicy.ThresholdMin: 90}, rules[1].Thresholds())
	assert.Equal(t, "architecture", rules[2].Subtype())
	assert.Equal(t, map[string]float64{gatepolicy.ThresholdMax: 0}, rules[2].Thresholds())
}

func TestUpdateProjectLanguages_NilBody(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{detail: testProjectDetail()})

	resp, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{
		Key:  "core",
		Body: nil,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectLanguages400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestUpdateProjectLanguages_NotFoundReturns404(t *testing.T) {
	getByKeyFinder := &fakeGetByKeyFinder{err: errNotFound}
	handler := newTestHandler(&fakeListFinder{}, getByKeyFinder)

	body := gen.UpdateLanguagesRequest{Languages: []string{"go"}}
	resp, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{
		Key:  "missing",
		Body: &body,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectLanguages404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestUpdateProjectLanguages_Success(t *testing.T) {
	detail := testProjectDetail()
	repo := memproject.NewProjectRepository()
	tid2, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	proj, err := projectagg.NewProject(tid2, projecttest.Key(t, detail.Key), projecttest.Name(t, detail.Name), projecttest.TargetPattern(t, detail.TargetPattern), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), proj))

	finder := &fakeGetByKeyFinder{detail: detailWithID(proj.ID().String())}
	handler := project.New(project.Deps{
		ListProjects:             projectlist.NewHandler(&fakeListFinder{}, uniformAnalyses{}),
		GetProject:               projectgetbykey.NewHandler(finder, uniformAnalyses{}),
		CreateProject:            projectcreate.NewHandler(repo),
		UpdateProjectLanguages:   updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate: updatequalitygate.NewHandler(repo),
	})

	body := gen.UpdateLanguagesRequest{Languages: []string{"go", "typescript"}}
	resp, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{
		Key:  "core",
		Body: &body,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectLanguages204Response)
	assert.True(t, ok, "expected 204 response, got %T", resp)
	assert.Zero(t, finder.getCalls, "an update only needs the id of the project")
	stored, err := repo.FindByID(context.Background(), tid2, proj.ID())
	require.NoError(t, err)
	require.Len(t, stored.Languages(), 2)
	assert.Equal(t, "go", stored.Languages()[0].String())
	assert.Equal(t, "typescript", stored.Languages()[1].String())
}

func newHandlerOverStaleRepo(t *testing.T) *project.Handler {
	t.Helper()
	detail := testProjectDetail()
	inner := memproject.NewProjectRepository()
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	proj, err := projectagg.NewProject(tid, projecttest.Key(t, detail.Key), projecttest.Name(t, detail.Name), projecttest.TargetPattern(t, detail.TargetPattern), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, inner.Save(context.Background(), proj))
	repo := &staleRepo{ProjectRepository: inner}
	return project.New(project.Deps{
		ListProjects:             projectlist.NewHandler(&fakeListFinder{}, uniformAnalyses{}),
		GetProject:               projectgetbykey.NewHandler(&fakeGetByKeyFinder{detail: detailWithID(proj.ID().String())}, uniformAnalyses{}),
		CreateProject:            projectcreate.NewHandler(repo),
		UpdateProjectLanguages:   updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate: updatequalitygate.NewHandler(repo),
	})
}

func TestUpdateProjectQualityGate_ConcurrentChangeReturns409(t *testing.T) {
	handler := newHandlerOverStaleRepo(t)
	rule := gen.QualityGateRule{Subtype: "code_quality", Strategy: gen.QualityGateStrategy{Type: "zero_tolerance"}}
	body := gen.QualityGate{Rules: []gen.QualityGateRule{rule}}

	resp, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{Key: "core", Body: &body})

	require.NoError(t, err)
	conflict, ok := resp.(gen.UpdateProjectQualityGate409JSONResponse)
	require.True(t, ok, "expected 409 response, got %T", resp)
	assert.Equal(t, int32(http.StatusConflict), conflict.Status)
}

func TestUpdateProjectLanguages_ConcurrentChangeReturns409(t *testing.T) {
	handler := newHandlerOverStaleRepo(t)
	body := gen.UpdateLanguagesRequest{Languages: []string{"go"}}

	resp, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{Key: "core", Body: &body})

	require.NoError(t, err)
	conflict, ok := resp.(gen.UpdateProjectLanguages409JSONResponse)
	require.True(t, ok, "expected 409 response, got %T", resp)
	assert.Equal(t, int32(http.StatusConflict), conflict.Status)
}

func TestListProjects_FinderError(t *testing.T) {
	listFinder := &fakeListFinder{err: errFake}
	handler := newTestHandler(listFinder, &fakeGetByKeyFinder{})

	resp, err := handler.ListProjects(authContext(), gen.ListProjectsRequestObject{})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestCreateProject_WithoutTargetPatternCoversTheWholeRepository(t *testing.T) {
	repo := memproject.NewProjectRepository()
	handler := project.New(project.Deps{
		ListProjects:             projectlist.NewHandler(&fakeListFinder{}, uniformAnalyses{}),
		GetProject:               projectgetbykey.NewHandler(&fakeGetByKeyFinder{}, uniformAnalyses{}),
		CreateProject:            projectcreate.NewHandler(repo),
		UpdateProjectLanguages:   updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate: updatequalitygate.NewHandler(repo),
	})

	body := gen.CreateProjectRequest{Key: "whole", Name: "Whole"}
	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: &body})

	require.NoError(t, err)
	created, ok := resp.(gen.CreateProject201JSONResponse)
	require.True(t, ok, "expected 201 response, got %T", resp)
	stored := storedProject(t, repo, created.ProjectId.String())
	assert.Equal(t, "//...", stored.Pattern().String())
}

func TestCreateProject_ExplicitEmptyTargetPatternIsRejected(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{})

	empty := ""
	body := gen.CreateProjectRequest{Key: "empty", Name: "Empty", TargetPattern: &empty}
	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateProject400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func storedCore(t *testing.T) (*memproject.ProjectRepository, projectagg.Project) {
	t.Helper()
	detail := testProjectDetail()
	repo := memproject.NewProjectRepository()
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	proj, err := projectagg.NewProject(tid, projecttest.Key(t, detail.Key), projecttest.Name(t, detail.Name), projecttest.TargetPattern(t, detail.TargetPattern), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), proj))
	return repo, proj
}

func handlerOver(repo *memproject.ProjectRepository, detail *projectgetbykey.ProjectDetail) *project.Handler {
	return project.New(project.Deps{
		ListProjects:               projectlist.NewHandler(&fakeListFinder{}, uniformAnalyses{}),
		GetProject:                 projectgetbykey.NewHandler(&fakeGetByKeyFinder{detail: detail}, uniformAnalyses{}),
		CreateProject:              projectcreate.NewHandler(repo),
		UpdateProjectLanguages:     updatelanguages.NewHandler(repo),
		UpdateProjectQualityGate:   updatequalitygate.NewHandler(repo),
		AdoptProjectQualityGate:    adoptinitialgate.NewHandler(repo),
		UpdateProjectDefaultBranch: updatedefaultbranch.NewHandler(repo),
	})
}

func zeroToleranceGate() gen.QualityGate {
	return gen.QualityGate{Rules: []gen.QualityGateRule{
		{Subtype: "code_quality", Strategy: gen.QualityGateStrategy{Type: "zero_tolerance"}},
	}}
}

func TestAdoptProjectQualityGate_SetsTheFirstGate(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	body := zeroToleranceGate()

	resp, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.AdoptProjectQualityGate201Response)
	require.True(t, ok, "expected 201 response, got %T", resp)
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	assert.Len(t, stored.GatePolicy().Rules(), 1)
}

func TestAdoptProjectQualityGate_ConflictsWhenTheProjectHasRules(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	body := zeroToleranceGate()
	_, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &body})
	require.NoError(t, err)
	stricter := gen.QualityGate{Rules: []gen.QualityGateRule{
		{Subtype: "sast", Strategy: gen.QualityGateStrategy{Type: "zero_tolerance"}},
	}}

	resp, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &stricter})

	require.NoError(t, err)
	conflict, ok := resp.(gen.AdoptProjectQualityGate409JSONResponse)
	require.True(t, ok, "expected 409 response, got %T", resp)
	assert.Equal(t, int32(http.StatusConflict), conflict.Status)
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	require.Len(t, stored.GatePolicy().Rules(), 1)
	assert.Equal(t, "code_quality", stored.GatePolicy().Rules()[0].Subtype())
}

func TestAdoptProjectQualityGate_RejectsAnInvalidGate(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	body := gen.QualityGate{Rules: []gen.QualityGateRule{
		{Subtype: "coverage", Strategy: gen.QualityGateStrategy{Type: "min_percentage"}},
	}}

	resp, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.AdoptProjectQualityGate400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestAdoptProjectQualityGate_NilBodyAndUnknownProject(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{detail: testProjectDetail()})
	resp, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core"})
	require.NoError(t, err)
	_, ok := resp.(gen.AdoptProjectQualityGate400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)

	missing := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{err: errNotFound})
	body := zeroToleranceGate()
	resp, err = missing.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "missing", Body: &body})
	require.NoError(t, err)
	_, ok = resp.(gen.AdoptProjectQualityGate404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestUpdateProjectDefaultBranch_Follows(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	body := gen.UpdateDefaultBranchRequest{DefaultBranch: "master"}

	resp, err := handler.UpdateProjectDefaultBranch(authContext(), gen.UpdateProjectDefaultBranchRequestObject{Key: "core", Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectDefaultBranch204Response)
	require.True(t, ok, "expected 204 response, got %T", resp)
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	assert.Equal(t, "master", stored.DefaultBranch().String())
}

func TestUpdateProjectDefaultBranch_RejectsAnInvalidBranch(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	body := gen.UpdateDefaultBranchRequest{DefaultBranch: "bad..name"}

	resp, err := handler.UpdateProjectDefaultBranch(authContext(), gen.UpdateProjectDefaultBranchRequestObject{Key: "core", Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectDefaultBranch400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestUpdateProjectDefaultBranch_NilBodyAndUnknownProject(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{detail: testProjectDetail()})
	resp, err := handler.UpdateProjectDefaultBranch(authContext(), gen.UpdateProjectDefaultBranchRequestObject{Key: "core"})
	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectDefaultBranch400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)

	missing := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{err: errNotFound})
	body := gen.UpdateDefaultBranchRequest{DefaultBranch: "master"}
	resp, err = missing.UpdateProjectDefaultBranch(authContext(), gen.UpdateProjectDefaultBranchRequestObject{Key: "missing", Body: &body})
	require.NoError(t, err)
	_, ok = resp.(gen.UpdateProjectDefaultBranch404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestCreateProject_WithADefaultBranch(t *testing.T) {
	repo := memproject.NewProjectRepository()
	handler := handlerOver(repo, nil)
	branch := "master"
	body := gen.CreateProjectRequest{Key: "svc", Name: "Svc", DefaultBranch: &branch}

	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: &body})

	require.NoError(t, err)
	created, ok := resp.(gen.CreateProject201JSONResponse)
	require.True(t, ok, "expected 201 response, got %T", resp)
	stored := storedProject(t, repo, created.ProjectId.String())
	assert.Equal(t, "master", stored.DefaultBranch().String())
}

func TestCreateProject_RejectsAnInvalidDefaultBranch(t *testing.T) {
	repo := memproject.NewProjectRepository()
	handler := handlerOver(repo, nil)
	branch := "bad..name"
	body := gen.CreateProjectRequest{Key: "svc", Name: "Svc", DefaultBranch: &branch}

	resp, err := handler.CreateProject(authContext(), gen.CreateProjectRequestObject{Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateProject400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func storedProject(t *testing.T, repo *memproject.ProjectRepository, id string) projectagg.Project {
	t.Helper()
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	projectID, err := valueobjects.ParseProjectID(id)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, projectID)
	require.NoError(t, err)
	return stored
}

func TestAGateWithoutRulesIsRefusedAndTheStoredGateStays(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	seed := zeroToleranceGate()
	_, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &seed})
	require.NoError(t, err)
	withoutRules := gen.QualityGate{}

	updated, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{Key: "core", Body: &withoutRules})
	require.NoError(t, err)
	adopted, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &withoutRules})
	require.NoError(t, err)

	refusedUpdate, ok := updated.(gen.UpdateProjectQualityGate400JSONResponse)
	require.True(t, ok, "expected 400 response, got %T", updated)
	assert.Contains(t, refusedUpdate.Title, "rules")
	_, ok = adopted.(gen.AdoptProjectQualityGate400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", adopted)
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	assert.Len(t, stored.GatePolicy().Rules(), 1)
}

func TestAnEmptyListOfRulesRemovesTheGateOnPurpose(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	seed := zeroToleranceGate()
	_, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &seed})
	require.NoError(t, err)
	removal := gen.QualityGate{Rules: []gen.QualityGateRule{}}

	resp, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{Key: "core", Body: &removal})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectQualityGate204Response)
	require.True(t, ok, "expected 204 response, got %T", resp)
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	assert.Empty(t, stored.GatePolicy().Rules())
}

func TestLanguagesWithoutTheListAreRefusedAndTheStoredOnesStay(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	seed := gen.UpdateLanguagesRequest{Languages: []string{"go"}}
	_, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{Key: "core", Body: &seed})
	require.NoError(t, err)
	withoutLanguages := gen.UpdateLanguagesRequest{}

	resp, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{Key: "core", Body: &withoutLanguages})

	require.NoError(t, err)
	refused, ok := resp.(gen.UpdateProjectLanguages400JSONResponse)
	require.True(t, ok, "expected 400 response, got %T", resp)
	assert.Contains(t, refused.Title, "languages")
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	assert.Len(t, stored.Languages(), 1)
}

func TestAnEmptyListOfLanguagesClearsThemOnPurpose(t *testing.T) {
	repo, proj := storedCore(t)
	handler := handlerOver(repo, detailWithID(proj.ID().String()))
	seed := gen.UpdateLanguagesRequest{Languages: []string{"go"}}
	_, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{Key: "core", Body: &seed})
	require.NoError(t, err)
	clearing := gen.UpdateLanguagesRequest{Languages: []string{}}

	resp, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{Key: "core", Body: &clearing})

	require.NoError(t, err)
	_, ok := resp.(gen.UpdateProjectLanguages204Response)
	require.True(t, ok, "expected 204 response, got %T", resp)
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := repo.FindByID(context.Background(), tid, proj.ID())
	require.NoError(t, err)
	assert.Empty(t, stored.Languages())
}

func TestAGateRuleThatLacksItsParametersIsRefusedAndNamed(t *testing.T) {
	tests := []struct {
		name     string
		subtype  string
		strategy gen.QualityGateStrategy
		named    string
	}{
		{name: "min percentage without min", subtype: "coverage",
			strategy: gen.QualityGateStrategy{Type: "min_percentage", MinPercentage: &gen.MinPercentageStrategy{}}, named: `"min" is required`},
		{name: "min new code coverage without min", subtype: "new_code_coverage",
			strategy: gen.QualityGateStrategy{Type: "min_new_code_coverage", MinNewCodeCoverage: &gen.MinNewCodeCoverageStrategy{}}, named: `"min" is required`},
		{name: "max violations without max", subtype: "architecture",
			strategy: gen.QualityGateStrategy{Type: "max_violations", MaxViolations: &gen.MaxViolationsStrategy{}}, named: `"max" is required`},
		{name: "count by severity with only max error", subtype: "code_quality",
			strategy: gen.QualityGateStrategy{Type: "count_by_severity", CountBySeverity: &gen.CountBySeverityStrategy{MaxError: wire.Of(int32(3))}}, named: `"max_warning" is required`},
		{name: "parameters of another strategy", subtype: "code_quality",
			strategy: gen.QualityGateStrategy{Type: "zero_tolerance", MinPercentage: &gen.MinPercentageStrategy{Min: wire.Of(50.0)}}, named: "min_percentage does not belong"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repo, proj := storedCore(t)
			handler := handlerOver(repo, detailWithID(proj.ID().String()))
			seed := zeroToleranceGate()
			_, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "core", Body: &seed})
			require.NoError(t, err)
			body := gen.QualityGate{Rules: []gen.QualityGateRule{{Subtype: testCase.subtype, Strategy: testCase.strategy}}}

			resp, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{Key: "core", Body: &body})

			require.NoError(t, err)
			refused, ok := resp.(gen.UpdateProjectQualityGate400JSONResponse)
			require.True(t, ok, "expected 400 response, got %T", resp)
			assert.Contains(t, refused.Title, testCase.subtype)
			assert.Contains(t, refused.Title, testCase.named)
			tid, err := tenant.ParseTenantID(testTenant)
			require.NoError(t, err)
			stored, err := repo.FindByID(context.Background(), tid, proj.ID())
			require.NoError(t, err)
			require.Len(t, stored.GatePolicy().Rules(), 1)
			assert.Equal(t, "code_quality", stored.GatePolicy().Rules()[0].Subtype())
		})
	}
}

func TestTheBodyOfARequestKeepsWhichParametersItCarried(t *testing.T) {
	var body gen.QualityGate

	require.NoError(t, json.Unmarshal([]byte(`{"rules":[
		{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{}}},
		{"subtype":"architecture","strategy":{"type":"max_violations","max_violations":{"max":0}}}]}`), &body))

	_, sent := body.Rules[0].Strategy.MinPercentage.Min.Get()
	assert.False(t, sent)
	value, sent := body.Rules[1].Strategy.MaxViolations.Max.Get()
	assert.True(t, sent)
	assert.Zero(t, value)
}

func TestAKeyThatCannotExistIsAProjectNotFoundOnEveryUpdate(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetByKeyFinder{})
	gate := zeroToleranceGate()
	branch := gen.UpdateDefaultBranchRequest{DefaultBranch: "master"}
	languages := gen.UpdateLanguagesRequest{Languages: []string{"go"}}

	quality, err := handler.UpdateProjectQualityGate(authContext(), gen.UpdateProjectQualityGateRequestObject{Key: "Not A Key", Body: &gate})
	require.NoError(t, err)
	assert.IsType(t, gen.UpdateProjectQualityGate404JSONResponse{}, quality)

	adopt, err := handler.AdoptProjectQualityGate(authContext(), gen.AdoptProjectQualityGateRequestObject{Key: "Not A Key", Body: &gate})
	require.NoError(t, err)
	assert.IsType(t, gen.AdoptProjectQualityGate404JSONResponse{}, adopt)

	follow, err := handler.UpdateProjectDefaultBranch(authContext(), gen.UpdateProjectDefaultBranchRequestObject{Key: "Not A Key", Body: &branch})
	require.NoError(t, err)
	assert.IsType(t, gen.UpdateProjectDefaultBranch404JSONResponse{}, follow)

	adopted, err := handler.UpdateProjectLanguages(authContext(), gen.UpdateProjectLanguagesRequestObject{Key: "Not A Key", Body: &languages})
	require.NoError(t, err)
	assert.IsType(t, gen.UpdateProjectLanguages404JSONResponse{}, adopted)
}

func TestTheProjectsSayWhetherAGateJudgedTheirLatestRun(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{items: []projectlist.ProjectSummary{testProjectSummary()}, total: 1}, &fakeGetByKeyFinder{detail: testProjectDetail()})

	listed, err := handler.ListProjects(authContext(), gen.ListProjectsRequestObject{})
	require.NoError(t, err)
	assert.True(t, listed.(gen.ListProjects200JSONResponse).Items[0].JudgedByGate)

	got, err := handler.GetProject(authContext(), gen.GetProjectRequestObject{Key: "core"})
	require.NoError(t, err)
	assert.True(t, got.(gen.GetProject200JSONResponse).JudgedByGate)
}
