package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	casefile "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/platform/wire"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func newQueryHandler(
	listFinder *fakeListFinder,
	getFinder *fakeGetFinder,
	findingFinder *fakeFindingFinder,
	projectIDs *fakeProjectIDs,
) *casefile.Handler {
	return casefile.New(casefile.Deps{
		ListCaseFiles: casefilelist.NewHandler(listFinder, fakeGavelspaceProjects{}, projectIDs, fakeProjectKeys{}),
		GetCaseFile:   casefileget.NewHandler(getFinder, fakeProjectKeys{}),
		ListFindings:  findinglist.NewHandler(findingFinder, fakeGavelspaceProjects{}, fakeProjectKeys{}, fakeFollowedBranches{}),
	})
}

func newMinimalHandler() *casefile.Handler {
	return casefile.New(casefile.Deps{
		Now: func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
}

const clientEvidenceID = "44444444-4444-4444-4444-444444444444"

const testTenant = "22222222-2222-2222-2222-222222222222"

func authContext() context.Context {
	return authContextFrom(context.Background())
}

func authContextFrom(ctx context.Context) context.Context {
	return auth.WithPrincipal(ctx, &auth.Principal{TenantID: testTenant})
}

func TestListCaseFiles_MissingProjectAndGavelspace(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{})

	require.NoError(t, err)
	_, ok := resp.(gen.ListCaseFiles400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestListCaseFiles_SaysWhenTheAnalysisDidNotCoverEverything(t *testing.T) {
	summary := testCaseFileSummary()
	summary.Incomplete = true
	handler := newQueryHandler(
		&fakeListFinder{items: []casefilelist.CaseFileSummary{summary}, total: 1},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{ProjectId: &projectUUID},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.True(t, jsonResp.Items[0].Incomplete)
}

func TestListCaseFiles_WithProjectID(t *testing.T) {
	summary := testCaseFileSummary()
	handler := newQueryHandler(
		&fakeListFinder{items: []casefilelist.CaseFileSummary{summary}, total: 1},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{ProjectId: &projectUUID},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, "abc123", jsonResp.Items[0].CommitSha)
	assert.Equal(t, "payments-api", jsonResp.Items[0].ProjectKey)
	assert.Equal(t, "main", jsonResp.Items[0].Branch)
	assert.Equal(t, "pass", jsonResp.Items[0].VerdictOutcome)
	require.NotNil(t, jsonResp.Items[0].TotalFindings)
	assert.Equal(t, int32(10), *jsonResp.Items[0].TotalFindings)
	assert.Equal(t, int32(2), jsonResp.Items[0].NewFindings)
	assert.Equal(t, int32(8), jsonResp.Items[0].ExistingFindings)
	assert.Equal(t, int32(3), jsonResp.Items[0].ResolvedFindings)
	require.NotNil(t, jsonResp.Items[0].CoveragePercent)
	assert.InDelta(t, 85.5, *jsonResp.Items[0].CoveragePercent, 0.01)
}

func TestListCaseFiles_AsksTheFinderForTheBranch(t *testing.T) {
	finder := &fakeListFinder{}
	handler := newQueryHandler(finder, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})
	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	branch := "feature/x"

	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{ProjectId: &projectUUID, Branch: &branch},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.ListCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Equal(t, "feature/x", finder.filters.Branch.String())
}

func TestListCaseFiles_ABlankBranchListsEveryBranch(t *testing.T) {
	finder := &fakeListFinder{}
	handler := newQueryHandler(finder, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})
	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	blank := ""

	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{ProjectId: &projectUUID, Branch: &blank},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.ListCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.True(t, finder.filters.Branch.IsZero())
}

func TestListCaseFiles_WithoutABranchListsEveryBranch(t *testing.T) {
	finder := &fakeListFinder{}
	handler := newQueryHandler(finder, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})
	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")

	_, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{ProjectId: &projectUUID},
	})

	require.NoError(t, err)
	assert.True(t, finder.filters.Branch.IsZero())
}

func TestListCaseFiles_EmptyList(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{items: nil, total: 0},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{ProjectId: &projectUUID},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Empty(t, jsonResp.Items)
	assert.Nil(t, jsonResp.NextCursor)
}

func TestListCaseFiles_FinderError(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{err: errFake},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{ProjectId: &projectUUID},
	})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestGetCaseFile_SaysWhenTheAnalysisDidNotCoverEverything(t *testing.T) {
	detail := testCaseFileDetail()
	detail.Incomplete = true
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{detail: detail}, &fakeFindingFinder{}, &fakeProjectIDs{})

	resp, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222"),
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetCaseFile200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.True(t, jsonResp.Incomplete)
}

func TestGetCaseFile_ReturnsDetail(t *testing.T) {
	detail := testCaseFileDetail()
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{detail: detail},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	resp, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222"),
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetCaseFile200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Equal(t, "abc123", jsonResp.CommitSha)
	assert.Equal(t, "payments-api", jsonResp.ProjectKey)
	assert.Equal(t, "main", jsonResp.Branch)
	assert.Equal(t, "pass", jsonResp.VerdictOutcome)
	require.NotNil(t, jsonResp.TotalFindings)
	assert.Equal(t, int32(10), *jsonResp.TotalFindings)
	assert.Equal(t, int32(2), jsonResp.NewFindings)
	assert.Equal(t, int32(8), jsonResp.ExistingFindings)
	assert.Equal(t, int32(3), jsonResp.ResolvedFindings)
	require.NotNil(t, jsonResp.CoveragePercent)
	assert.InDelta(t, 85.5, *jsonResp.CoveragePercent, 0.01)
	require.Len(t, jsonResp.Evidences, 1)
	assert.Equal(t, "code_quality", jsonResp.Evidences[0].Subtype)
	assert.Equal(t, "golangci-lint", jsonResp.Evidences[0].Source)
	require.Len(t, jsonResp.Rulings, 1)
	assert.Equal(t, "code_quality", jsonResp.Rulings[0].Subtype)
	assert.True(t, jsonResp.Rulings[0].Passed)
	assert.Equal(t, "0 findings", jsonResp.Rulings[0].Detail)
	require.NotNil(t, jsonResp.Rulings[0].State)
	assert.Equal(t, "passed", *jsonResp.Rulings[0].State)
}

func TestGetCaseFile_NotFoundReturns404(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{err: errNotFound},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	resp, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222"),
	})

	require.NoError(t, err)
	_, ok := resp.(gen.GetCaseFile404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestListFindings_ReturnsItems(t *testing.T) {
	finding := testFindingView()
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{},
		&fakeFindingFinder{items: []findinglist.FindingView{finding}, total: 1},
		&fakeProjectIDs{},
	)

	cfID := httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")
	resp, err := handler.ListFindings(authContext(), gen.ListFindingsRequestObject{
		Params: gen.ListFindingsParams{CasefileId: &cfID},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListFindings200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, "golangci-lint", jsonResp.Items[0].Tool)
	assert.Equal(t, "errcheck", jsonResp.Items[0].RuleId)
	assert.Equal(t, "warning", jsonResp.Items[0].Severity)
	assert.Equal(t, "main.go", jsonResp.Items[0].FilePath)
	assert.Equal(t, int32(10), jsonResp.Items[0].Line)
	assert.Equal(t, "unchecked error", jsonResp.Items[0].Message)
	assert.Equal(t, "fp1", jsonResp.Items[0].Fingerprint)
	assert.Equal(t, "new", jsonResp.Items[0].Status)
	assert.Equal(t, "core", jsonResp.Items[0].ProjectKey)
	assert.Equal(t, "master", jsonResp.Items[0].Branch)
}

func TestListFindings_AnIdThatIsNotOneAnswers400(t *testing.T) {
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})
	nothing := httpx.ParseUUIDOrZero("00000000-0000-0000-0000-000000000000")

	resp, err := handler.ListFindings(authContext(), gen.ListFindingsRequestObject{
		Params: gen.ListFindingsParams{ProjectId: &nothing},
	})

	require.NoError(t, err)
	bad, ok := resp.(gen.ListFindings400JSONResponse)
	require.True(t, ok, "expected 400 response, got %T", resp)
	assert.Contains(t, bad.Title, "project id")
}

func TestListFindings_ASeverityOrStatusThatDoesNotExistAnswers400WithTheAcceptedValues(t *testing.T) {
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})
	severity := gen.ListFindingsParamsSeverity("critical")
	status := gen.ListFindingsParamsStatus("resolved")

	for name, params := range map[string]gen.ListFindingsParams{
		"severity": {Severity: &severity},
		"status":   {Status: &status},
	} {
		resp, err := handler.ListFindings(authContext(), gen.ListFindingsRequestObject{Params: params})

		require.NoError(t, err, name)
		bad, ok := resp.(gen.ListFindings400JSONResponse)
		require.True(t, ok, "%s: expected 400 response, got %T", name, resp)
		assert.Contains(t, bad.Title, name)
		assert.Contains(t, bad.Title, "is not one of")
	}
}

func TestListFindings_EmptyResults(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{},
		&fakeFindingFinder{items: nil, total: 0},
		&fakeProjectIDs{},
	)

	cfID := httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")
	resp, err := handler.ListFindings(authContext(), gen.ListFindingsRequestObject{
		Params: gen.ListFindingsParams{CasefileId: &cfID},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListFindings200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Empty(t, jsonResp.Items)
	assert.Nil(t, jsonResp.NextCursor)
}

func TestListProjectCaseFiles_ReturnsItems(t *testing.T) {
	summary := testCaseFileSummary()
	handler := newQueryHandler(
		&fakeListFinder{items: []casefilelist.CaseFileSummary{summary}, total: 1},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{id: "11111111-1111-1111-1111-111111111111"},
	)

	resp, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{
		Key: "core",
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjectCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, "abc123", jsonResp.Items[0].CommitSha)
}

func TestListProjectCaseFiles_AsksTheFinderForTheBranch(t *testing.T) {
	finder := &fakeListFinder{}
	handler := newQueryHandler(finder, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{id: "11111111-1111-1111-1111-111111111111"})
	branch := "feature/x"

	resp, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{
		Key: "core", Params: gen.ListProjectCaseFilesParams{Branch: &branch},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.ListProjectCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Equal(t, "feature/x", finder.filters.Branch.String())
}

func TestListProjectCaseFiles_ABlankOrMissingBranchListsEveryBranch(t *testing.T) {
	blank := " "
	for name, params := range map[string]gen.ListProjectCaseFilesParams{"blank": {Branch: &blank}, "missing": {}} {
		t.Run(name, func(t *testing.T) {
			finder := &fakeListFinder{}
			handler := newQueryHandler(finder, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{id: "11111111-1111-1111-1111-111111111111"})

			_, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{Key: "core", Params: params})

			require.NoError(t, err)
			assert.True(t, finder.filters.Branch.IsZero())
		})
	}
}

func TestListProjectCaseFiles_OnlyStateAsksTheFinderForTheRunsThatAreTheState(t *testing.T) {
	yes, no := true, false
	for name, tcase := range map[string]struct {
		asked *bool
		want  bool
	}{"true": {&yes, true}, "false": {&no, false}, "missing": {nil, false}} {
		t.Run(name, func(t *testing.T) {
			finder := &fakeListFinder{}
			handler := newQueryHandler(finder, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{id: "11111111-1111-1111-1111-111111111111"})

			_, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{Key: "core", Params: gen.ListProjectCaseFilesParams{OnlyState: tcase.asked}})

			require.NoError(t, err)
			assert.Equal(t, tcase.want, finder.filters.OnlyState)
		})
	}
}

func TestListCaseFiles_OnlyStateAsksTheFinderForTheRunsThatAreTheState(t *testing.T) {
	yes := true
	gavelspace := "acme"
	finder := &fakeListFinder{}
	handler := newQueryHandler(finder, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})

	_, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{Params: gen.ListCaseFilesParams{Gavelspace: &gavelspace, OnlyState: &yes}})

	require.NoError(t, err)
	assert.True(t, finder.filters.OnlyState)
}

func TestListProjectCaseFiles_ProjectNotFoundReturns404(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{err: errNotFound},
	)

	resp, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{
		Key: "missing",
	})

	require.NoError(t, err)
	_, ok := resp.(gen.ListProjectCaseFiles404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestCreateCaseFile_NilBodyReturns400(t *testing.T) {
	handler := newMinimalHandler()

	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: nil,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateCaseFile400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestIngestCaseFileEvidence_NilBodyReturns400(t *testing.T) {
	handler := newMinimalHandler()

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id:   httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222"),
		Body: nil,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.IngestCaseFileEvidence400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestFinalizeCaseFile_NilBodyReturns400(t *testing.T) {
	handler := newMinimalHandler()

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222"),
		Body: nil,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.FinalizeCaseFile400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func newMutationHandler(t *testing.T) (*casefile.Handler, *memcf.CaseFileRepository, *memproject.ProjectRepository) {
	t.Helper()
	cfRepo := memcf.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()

	createH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), memcf.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})
	baselines := memcf.NewBaselineRepository()
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselines))

	handler := casefile.New(casefile.Deps{
		CreateCaseFile:   createH,
		IngestEvidence:   ingestH,
		FinalizeCaseFile: finalizeH,
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	return handler, cfRepo, projRepo
}

func seedProject(t *testing.T, repo *memproject.ProjectRepository) projectagg.Project {
	t.Helper()
	tid, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	p, err := projectagg.NewProject(tid, projecttest.Key(t, "core"), projecttest.Name(t, "Core"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), p))
	return p
}

func TestCreateCaseFile_Success(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)

	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{
			ProjectId: httpx.ParseUUIDOrZero(p.ID().String()),
			CommitSha: "abc123",
			Branch:    "main",
		},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.CreateCaseFile201JSONResponse)
	require.True(t, ok, "expected 201 response, got %T", resp)
	assert.NotEqual(t, httpx.ParseUUIDOrZero("00000000-0000-0000-0000-000000000000"), jsonResp.CaseFileId)
}

func TestCreateCaseFile_ProjectNotFoundReturns404(t *testing.T) {
	handler, _, _ := newMutationHandler(t)

	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{
			ProjectId: httpx.ParseUUIDOrZero("99999999-9999-9999-9999-999999999999"),
			CommitSha: "abc123",
			Branch:    "main",
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateCaseFile404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestCreateCaseFile_InvalidBodyReturns400(t *testing.T) {
	handler, _, _ := newMutationHandler(t)

	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{
			ProjectId: httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111"),
			CommitSha: "",
			Branch:    "main",
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateCaseFile400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestCreateCaseFile_WithStartedAtAndFreshEvaluation(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	project := seedProject(t, projRepo)

	started := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	fresh := true
	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{
			ProjectId:       httpx.ParseUUIDOrZero(project.ID().String()),
			CommitSha:       "def456",
			Branch:          "feature",
			StartedAt:       &started,
			FreshEvaluation: &fresh,
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.CreateCaseFile201JSONResponse)
	assert.True(t, ok, "expected 201 response, got %T", resp)
}

func createCaseFileViaHandler(t *testing.T, handler *casefile.Handler, projectID string) string {
	t.Helper()
	resp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{
			ProjectId: httpx.ParseUUIDOrZero(projectID),
			CommitSha: "abc123",
			Branch:    "main",
		},
	})
	require.NoError(t, err)
	created, ok := resp.(gen.CreateCaseFile201JSONResponse)
	require.True(t, ok, "expected 201, got %T", resp)
	return created.CaseFileId.String()
}

func TestIngestCaseFileEvidence_FindingsSuccess(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	findings := []gen.IngestFinding{
		{
			Tool:        "golangci-lint",
			RuleId:      "errcheck",
			Severity:    "warning",
			FilePath:    "main.go",
			Line:        42,
			Message:     "unchecked error",
			Fingerprint: "fp-001",
		},
	}
	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.CodeQuality,
			Source:      "golangci-lint",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Findings:    &findings,
		},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.IngestCaseFileEvidence201JSONResponse)
	require.True(t, ok, "expected 201 response, got %T", resp)
	assert.NotEqual(t, httpx.ParseUUIDOrZero("00000000-0000-0000-0000-000000000000"), jsonResp.EvidenceId)
}

func TestIngestCaseFileEvidence_AFindingOfABridgeIsStoredAsOfABridge(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	bridge := gen.IngestFindingProvenanceBridge
	findings := []gen.IngestFinding{{
		Tool: "bridge", RuleId: "r", Severity: "warning", FilePath: "main.go", Line: 1, Message: "m",
		Fingerprint: "fp-bridge", Provenance: &bridge,
	}}

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype: gen.CodeQuality, Source: "bridge",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Findings: &findings,
		},
	})

	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	held := stored.Evidences()
	require.Len(t, held, 1)
	content, ok := held[0].Content().(finding.Content)
	require.True(t, ok)
	require.Len(t, content.Findings(), 1)
	assert.Equal(t, "bridge", content.Findings()[0].Provenance().String())
}

func TestIngestCaseFileEvidence_CoverageWithByFileAndByLanguage(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	byLanguage := []gen.IngestLanguageStats{
		{Language: "go", TotalLines: 1000, CoveredLines: 800},
	}
	byFile := []gen.IngestFileCoverage{
		{FilePath: "main.go", CoveredLines: []int32{1, 2, 3}, UncoveredLines: []int32{4, 5}},
	}
	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.Coverage,
			Source:      "lcov",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Coverage: &gen.IngestCoverage{
				TotalLines:   wire.Of(int32(1000)),
				CoveredLines: wire.Of(int32(800)),
				ByLanguage:   &byLanguage,
				ByFile:       &byFile,
			},
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.IngestCaseFileEvidence201JSONResponse)
	assert.True(t, ok, "expected 201 response, got %T", resp)
}

func TestIngestCaseFileEvidence_CoverageKeepsTheFilesWithoutAnyTest(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	untested := []string{"cmd/main.go", "cmd/serve.go"}

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.Coverage,
			Source:      "bazel",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Coverage:    &gen.IngestCoverage{TotalLines: wire.Of(int32(10)), CoveredLines: wire.Of(int32(5)), UntestedFiles: &untested},
		},
	})

	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	content, ok := stored.Evidences()[0].Content().(coverage.Content)
	require.True(t, ok)
	assert.Equal(t, untested, content.UntestedFiles())
}

func TestIngestCaseFileEvidence_CoverageFromAnOlderClientHasNoUntestedFiles(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.Coverage,
			Source:      "bazel",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Coverage:    &gen.IngestCoverage{TotalLines: wire.Of(int32(10)), CoveredLines: wire.Of(int32(5))},
		},
	})

	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	content, ok := stored.Evidences()[0].Content().(coverage.Content)
	require.True(t, ok)
	assert.Empty(t, content.UntestedFiles())
}

func TestIngestCaseFileEvidence_ArchitectureViolations(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.Architecture,
			Source:      "archtest",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Architecture: &gen.IngestArchitecture{
				Violations: []gen.IngestViolation{
					{Rule: "domain-imports", SourcePkg: "domain/casefile", TargetPkg: "infrastructure/db", Message: "domain must not import infrastructure"},
				},
			},
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.IngestCaseFileEvidence201JSONResponse)
	assert.True(t, ok, "expected 201 response, got %T", resp)
}

func TestIngestCaseFileEvidence_LicenseDependencies(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.License,
			Source:      "license-checker",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			License: &gen.IngestLicense{
				Dependencies: []gen.IngestDependency{
					{Name: "testify", Version: "1.9.0", License: "MIT"},
					{Name: "chi", Version: "5.0.0", License: "MIT"},
				},
			},
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.IngestCaseFileEvidence201JSONResponse)
	assert.True(t, ok, "expected 201 response, got %T", resp)
}

func TestIngestCaseFileEvidence_NewCodeCoverage(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.NewCodeCoverage,
			Source:      "diff-cover",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			NewCodeCoverage: &gen.IngestNewCodeCoverage{
				CoveredLines:   wire.Of(int32(45)),
				CoverableLines: wire.Of(int32(50)),
			},
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.IngestCaseFileEvidence201JSONResponse)
	assert.True(t, ok, "expected 201 response, got %T", resp)
}

func TestIngestCaseFileEvidence_NewCodeCoverageKeepsTheFilesThatWereNotMeasured(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	unmeasured := []string{"core/a.go", "core/b.go"}

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.NewCodeCoverage,
			Source:      "gavel",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			NewCodeCoverage: &gen.IngestNewCodeCoverage{
				CoveredLines:    wire.Of(int32(0)),
				CoverableLines:  wire.Of(int32(8)),
				UnmeasuredFiles: &unmeasured,
			},
		},
	})

	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	patch, ok := stored.Evidences()[0].Content().(coverage.PatchContent)
	require.True(t, ok)
	assert.Equal(t, unmeasured, patch.UnmeasuredFiles())
}

func TestIngestCaseFileEvidence_NewCodeCoverageKeepsTheFilesNoTestCovers(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	uncovered := []string{"core/a.go", "core/b.go"}

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.NewCodeCoverage,
			Source:      "gavel",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			NewCodeCoverage: &gen.IngestNewCodeCoverage{
				CoveredLines:   wire.Of(int32(2)),
				CoverableLines: wire.Of(int32(8)),
				UncoveredFiles: &uncovered,
			},
		},
	})

	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	patch, ok := stored.Evidences()[0].Content().(coverage.PatchContent)
	require.True(t, ok)
	assert.Equal(t, uncovered, patch.UncoveredFiles())
}

func TestFinalizeCaseFile_TheRulingNamesTheTestsThatFailed(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)
	failed := []string{"//core:a_test", "//core:b_test"}

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID), Body: &gen.FinalizeCaseFileRequest{Tests: gen.Failed, FailedTests: &failed},
	})

	require.NoError(t, err)
	finalized, ok := resp.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "expected 200 response, got %T", resp)
	require.NotNil(t, finalized.Verdict.Rulings)
	var detail string
	for _, ruling := range *finalized.Verdict.Rulings {
		if ruling.Subtype == "tests" {
			detail = ruling.Detail
		}
	}
	assert.Equal(t, "tests failed: //core:a_test, //core:b_test", detail)
}

func TestIngestCaseFileEvidence_EmptyContentReturns400(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.CodeQuality,
			Source:      "golangci-lint",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.IngestCaseFileEvidence400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestIngestCaseFileEvidence_CaseFileNotFoundReturns404(t *testing.T) {
	handler, _, _ := newMutationHandler(t)

	findings := []gen.IngestFinding{
		{Tool: "lint", RuleId: "r1", Severity: "error", FilePath: "a.go", Line: 1, Message: "msg", Fingerprint: "fp1"},
	}
	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero("99999999-9999-9999-9999-999999999999"),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.CodeQuality,
			Source:      "lint",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Findings:    &findings,
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.IngestCaseFileEvidence404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestFinalizeCaseFile_CaseFileNotFoundReturns404(t *testing.T) {
	handler, _, _ := newMutationHandler(t)

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero("99999999-9999-9999-9999-999999999999"),
		Body: &gen.FinalizeCaseFileRequest{
			Tests: gen.Passed,
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.FinalizeCaseFile404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestFinalizeCaseFile_FinalizingAgainAnswersTheSameVerdict(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)
	request := gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID), Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed},
	}

	first, err := handler.FinalizeCaseFile(authContext(), request)
	require.NoError(t, err)
	again, err := handler.FinalizeCaseFile(authContext(), request)
	require.NoError(t, err)

	firstOK, ok := first.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "first finalize should succeed, got %T", first)
	againOK, ok := again.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "finalizing again should answer 200, got %T", again)
	assert.Equal(t, firstOK.Verdict, againOK.Verdict)
	assert.Equal(t, firstOK.Counters, againOK.Counters)
}

func TestFinalizeCaseFile_ABaselineThatCouldNotBeRecordedIsAnError(t *testing.T) {
	cfRepo := memcf.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	baselines := &failingBaselines{BaselineRepository: memcf.NewBaselineRepository()}
	policies := judgingPolicies(projRepo)
	handler := casefile.New(casefile.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, baselines, recordbaseline.NewHandler(cfRepo, policies, baselines)),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)
	baselines.failing = true

	_, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID), Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed},
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "record the baseline")
}

func TestMapFinalizeError_NotFound(t *testing.T) {
	handler, _, _ := newMutationHandler(t)

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero("99999999-9999-9999-9999-999999999999"),
		Body: &gen.FinalizeCaseFileRequest{
			Tests: gen.Passed,
		},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.FinalizeCaseFile404JSONResponse)
	assert.True(t, ok, "expected 404 from mapFinalizeError, got %T", resp)
}

func TestIngestCaseFileEvidence_WithClientSuppliedID(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	clientID := clientEvidenceID
	findings := []gen.IngestFinding{
		{Tool: "lint", RuleId: "r1", Severity: "error", FilePath: "a.go", Line: 1, Message: "msg", Fingerprint: "fp1"},
	}
	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.CodeQuality,
			Source:      "lint",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Id:          &clientID,
			Findings:    &findings,
		},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.IngestCaseFileEvidence201JSONResponse)
	require.True(t, ok, "expected 201 response, got %T", resp)
	assert.Equal(t, httpx.ParseUUIDOrZero(clientID), jsonResp.EvidenceId)
}

func TestListCaseFiles_WithGavelspaceParam(t *testing.T) {
	summary := testCaseFileSummary()
	handler := newQueryHandler(
		&fakeListFinder{items: []casefilelist.CaseFileSummary{summary}, total: 1},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	gavelspace := "gavel"
	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{
		Params: gen.ListCaseFilesParams{Gavelspace: &gavelspace},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListCaseFiles200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
}

func TestGetCaseFile_FinderErrorReturnsError(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{err: errFake},
		&fakeFindingFinder{},
		&fakeProjectIDs{},
	)

	resp, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222"),
	})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestListFindings_WithAllFilterParams(t *testing.T) {
	finding := testFindingView()
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{},
		&fakeFindingFinder{items: []findinglist.FindingView{finding}, total: 1},
		&fakeProjectIDs{},
	)

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	cfUUID := httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")
	tool := "golangci-lint"
	severity := gen.ListFindingsParamsSeverity("warning")
	status := gen.ListFindingsParamsStatus("new")
	filePath := "main.go"
	gavelspace := "gavel"
	resp, err := handler.ListFindings(authContext(), gen.ListFindingsRequestObject{
		Params: gen.ListFindingsParams{
			ProjectId:  &projectUUID,
			CasefileId: &cfUUID,
			Tool:       &tool,
			Severity:   &severity,
			Status:     &status,
			FilePath:   &filePath,
			Gavelspace: &gavelspace,
		},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListFindings200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
}

func TestListFindings_FinderErrorReturnsError(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{},
		&fakeFindingFinder{err: errFake},
		&fakeProjectIDs{},
	)

	cfUUID := httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")
	resp, err := handler.ListFindings(authContext(), gen.ListFindingsRequestObject{
		Params: gen.ListFindingsParams{CasefileId: &cfUUID},
	})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestListProjectCaseFiles_FinderErrorReturnsError(t *testing.T) {
	handler := newQueryHandler(
		&fakeListFinder{},
		&fakeGetFinder{},
		&fakeFindingFinder{},
		&fakeProjectIDs{err: errFake},
	)

	resp, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{
		Key: "core",
	})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestGetProjectBaseline_Success(t *testing.T) {
	projRepo := memproject.NewProjectRepository()
	p := seedProject(t, projRepo)
	projectIDs := &fakeProjectIDs{id: p.ID().String()}
	handler := casefile.New(casefile.Deps{
		GetBaseline: getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(memcf.NewBaselineRepository()), projectIDs, memcf.LocalRegistry{}),
		Now:         func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})

	resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{
		Key: "core",
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetProjectBaseline200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	assert.NotNil(t, jsonResp.Fingerprints)
	assert.NotNil(t, jsonResp.ArchitectureIds)
}

func getBaselineResponse(t *testing.T, stored standing.Standing) gen.GetProjectBaseline200JSONResponse {
	t.Helper()
	projRepo := memproject.NewProjectRepository()
	project := seedProject(t, projRepo)
	baselines := memcf.NewBaselineRepository()
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	casefiletest.SeedBaseline(t, baselines, tenantID, project.ID(), "main", stored)
	projectIDs := &fakeProjectIDs{id: project.ID().String()}
	handler := casefile.New(casefile.Deps{
		GetBaseline: getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(baselines), projectIDs, memcf.LocalRegistry{}),
		Now:         func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})

	resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{Key: "core"})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetProjectBaseline200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	return jsonResp
}

func TestGetProjectBaseline_FilesTheFingerprintsBySubtype(t *testing.T) {
	jsonResp := getBaselineResponse(t, standing.New(
		casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}),
		standing.UnknownViolations(), standing.Unmeasured()))

	require.NotNil(t, jsonResp.FingerprintsBySubtype)
	assert.Equal(t, map[string][]string{"code_quality": {"q1"}, "sast": {}}, *jsonResp.FingerprintsBySubtype)
	assert.Equal(t, []string{"q1"}, jsonResp.Fingerprints)
}

func TestGetProjectBaseline_SendsAnEmptyObjectWhenTheFindingsAreNotKnown(t *testing.T) {
	jsonResp := getBaselineResponse(t, standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"v"}), standing.Unmeasured()))

	require.NotNil(t, jsonResp.FingerprintsBySubtype)
	assert.Empty(t, *jsonResp.FingerprintsBySubtype)
}

func TestGetProjectBaseline_PublishesTheCoverageOfTheBaseline(t *testing.T) {
	jsonResp := getBaselineResponse(t, standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), casefiletest.Measured(t, 82.5)))

	require.NotNil(t, jsonResp.CoveragePercent)
	assert.InDelta(t, 82.5, *jsonResp.CoveragePercent, 0.001)
}

func TestGetProjectBaseline_PublishesNoCoverageWhenTheBaselineDoesNotKnowIt(t *testing.T) {
	jsonResp := getBaselineResponse(t, casefiletest.Standing([]string{"fp"}, nil))

	assert.Nil(t, jsonResp.CoveragePercent)
}

func TestGetProjectBaseline_ReportsTheKnownViolationsAsKnown(t *testing.T) {
	jsonResp := getBaselineResponse(t, casefiletest.Standing([]string{"fp"}, []string{}))

	require.NotNil(t, jsonResp.ArchitectureKnown)
	assert.True(t, *jsonResp.ArchitectureKnown)
}

func TestGetProjectBaseline_ReportsTheUnknownViolationsAsNotKnown(t *testing.T) {
	jsonResp := getBaselineResponse(t, casefiletest.Standing([]string{"fp"}, nil))

	require.NotNil(t, jsonResp.ArchitectureKnown)
	assert.False(t, *jsonResp.ArchitectureKnown)
}

func TestGetProjectBaseline_WithBranchParam(t *testing.T) {
	projRepo := memproject.NewProjectRepository()
	p := seedProject(t, projRepo)
	projectIDs := &fakeProjectIDs{id: p.ID().String()}
	handler := casefile.New(casefile.Deps{
		GetBaseline: getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(memcf.NewBaselineRepository()), projectIDs, memcf.LocalRegistry{}),
		Now:         func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})

	branch := "develop"
	resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{
		Key:    "core",
		Params: gen.GetProjectBaselineParams{Branch: &branch},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetProjectBaseline200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	assert.False(t, jsonResp.HasPrevious)
}

func TestGetProjectBaseline_BlankBranchParamMeansTheDefaultBranch(t *testing.T) {
	projRepo := memproject.NewProjectRepository()
	p := seedProject(t, projRepo)
	projectIDs := &fakeProjectIDs{id: p.ID().String()}
	handler := casefile.New(casefile.Deps{
		GetBaseline: getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(memcf.NewBaselineRepository()), projectIDs, memcf.LocalRegistry{}),
		Now:         func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})

	branch := " "
	resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{
		Key:    "core",
		Params: gen.GetProjectBaselineParams{Branch: &branch},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.GetProjectBaseline200JSONResponse)
	assert.True(t, ok, "expected 200, got %T", resp)
}

func TestGetProjectBaseline_ProjectNotFoundReturns404(t *testing.T) {
	projRepo := memproject.NewProjectRepository()
	projectIDs := &fakeProjectIDs{err: errNotFound}
	handler := casefile.New(casefile.Deps{
		GetBaseline: getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(memcf.NewBaselineRepository()), projectIDs, memcf.LocalRegistry{}),
		Now:         func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})

	resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{
		Key: "missing",
	})

	require.NoError(t, err)
	_, ok := resp.(gen.GetProjectBaseline404JSONResponse)
	assert.True(t, ok, "expected 404, got %T", resp)
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(memproject.NewPolicyFinder(projects)))
}

type failingSaves struct {
	*memcf.CaseFileRepository
	failing bool
}

func (r *failingSaves) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	if r.failing {
		return casefileagg.ErrConcurrentUpdate
	}
	if err := r.CaseFileRepository.Save(ctx, caseFile); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func newHandlerOver(cfRepo casefilerepo.CaseFileRepository, projRepo *memproject.ProjectRepository) *casefile.Handler {
	baselines := memcf.NewBaselineRepository()
	return casefile.New(casefile.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselines)),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
}

func ingestNoFindings(t *testing.T, handler *casefile.Handler, cfID string) {
	t.Helper()
	none := []gen.IngestFinding{}
	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype: gen.CodeQuality, Source: "lint",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Findings: &none,
		},
	})
	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
}

func TestFinalizeCaseFile_ACaseFileWithoutEvidenceIsNotJudgedAndAnswers409(t *testing.T) {
	cfRepo := memcf.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	handler := newHandlerOver(cfRepo, projRepo)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(cfID),
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed},
	})

	require.NoError(t, err)
	conflict, ok := resp.(gen.FinalizeCaseFile409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "no evidence")
	owner, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), owner, mustCaseFileID(t, cfID))
	require.NoError(t, err)
	_, judged := stored.Verdict()
	assert.False(t, judged)
}

func mustCaseFileID(t *testing.T, raw string) casefilevo.CaseFileID {
	t.Helper()
	id, err := casefilevo.ParseCaseFileID(raw)
	require.NoError(t, err)
	return id
}

func evidenceBody(evidenceID *string) *gen.IngestEvidenceRequest {
	findings := []gen.IngestFinding{{
		Tool: "golangci-lint", RuleId: "errcheck", Severity: "warning", FilePath: "main.go",
		Line: 1, Message: "unchecked", Fingerprint: "fp-conflict",
	}}
	return &gen.IngestEvidenceRequest{
		Id: evidenceID, Subtype: gen.CodeQuality, Source: "lint",
		CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Findings: &findings,
	}
}

func TestIngestCaseFileEvidence_AfterTheVerdictReturns409(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)
	finalized, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(cfID),
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed},
	})
	require.NoError(t, err)
	require.IsType(t, gen.FinalizeCaseFile200JSONResponse{}, finalized)

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID), Body: evidenceBody(nil),
	})

	require.NoError(t, err)
	conflict, ok := resp.(gen.IngestCaseFileEvidence409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "already judged")
}

func TestIngestCaseFileEvidence_IdOfAnotherCaseFileReturns409(t *testing.T) {
	cfRepo := memcf.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	handler := newHandlerOver(cfRepo, projRepo)
	p := seedProject(t, projRepo)
	first := createCaseFileViaHandler(t, handler, p.ID().String())
	secondResp, err := handler.CreateCaseFile(authContext(), gen.CreateCaseFileRequestObject{
		Body: &gen.CreateCaseFileRequest{ProjectId: httpx.ParseUUIDOrZero(p.ID().String()), CommitSha: "def456", Branch: "main"},
	})
	require.NoError(t, err)
	second := secondResp.(gen.CreateCaseFile201JSONResponse).CaseFileId.String()
	shared := "33333333-3333-3333-3333-333333333333"
	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(first), Body: evidenceBody(&shared),
	})
	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)

	resp, err = handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(second), Body: evidenceBody(&shared),
	})

	require.NoError(t, err)
	conflict, ok := resp.(gen.IngestCaseFileEvidence409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "belongs to another case file")
}

func TestIngestCaseFileEvidence_TheSameIdWithOtherContentReturns409AndKeepsTheFirst(t *testing.T) {
	cfRepo := memcf.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	handler := newHandlerOver(cfRepo, projRepo)
	p := seedProject(t, projRepo)
	caseFile := createCaseFileViaHandler(t, handler, p.ID().String())
	sent := clientEvidenceID
	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(caseFile), Body: evidenceBody(&sent),
	})
	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	other := evidenceBody(&sent)
	otherFindings := []gen.IngestFinding{{
		Tool: "golangci-lint", RuleId: "errcheck", Severity: "warning", FilePath: "main.go",
		Line: 2, Message: "unchecked", Fingerprint: "fp-other",
	}}
	other.Findings = &otherFindings

	resp, err = handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(caseFile), Body: other,
	})

	require.NoError(t, err)
	conflict, ok := resp.(gen.IngestCaseFileEvidence409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, sent)
	assert.Contains(t, conflict.Title, "other content")
}

func TestIngestCaseFileEvidence_TheSameIdWithTheSameContentIsAccepted(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	caseFile := createCaseFileViaHandler(t, handler, p.ID().String())
	sent := clientEvidenceID
	for range 2 {
		resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
			Id: httpx.ParseUUIDOrZero(caseFile), Body: evidenceBody(&sent),
		})
		require.NoError(t, err)
		require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	}
}

func TestCreateCaseFile_ASecondRunOfTheSameCommitIsOpenedAlongTheFirst(t *testing.T) {
	cfRepo := memcf.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	handler := newHandlerOver(cfRepo, projRepo)
	p := seedProject(t, projRepo)

	first := createCaseFileViaHandler(t, handler, p.ID().String())
	second := createCaseFileViaHandler(t, handler, p.ID().String())

	assert.NotEqual(t, first, second)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	for _, opened := range []string{first, second} {
		openedID, err := casefilevo.ParseCaseFileID(opened)
		require.NoError(t, err)
		_, err = cfRepo.FindByID(context.Background(), tenantID, openedID)
		require.NoError(t, err)
	}
}

func TestFinalizeCaseFile_ConcurrentChangeReturns409WithItsOwnText(t *testing.T) {
	cfRepo := &failingSaves{CaseFileRepository: memcf.NewCaseFileRepository()}
	projRepo := memproject.NewProjectRepository()
	handler := newHandlerOver(cfRepo, projRepo)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)
	cfRepo.failing = true

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(cfID),
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed},
	})

	require.NoError(t, err)
	conflict, ok := resp.(gen.FinalizeCaseFile409JSONResponse)
	require.True(t, ok, "expected 409, got %T", resp)
	assert.Contains(t, conflict.Title, "sending it again is safe")
	assert.NotContains(t, conflict.Title, "already judged")
}

func TestFinalizeCaseFile_JudgesTheRunWithTheGateOfTheProject(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(cfID),
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Failed},
	})

	require.NoError(t, err)
	judged, ok := resp.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	assert.Equal(t, gen.Fail, judged.Verdict.Outcome)
	require.NotNil(t, judged.Verdict.Rulings)
	subtypes := make([]string, 0, len(*judged.Verdict.Rulings))
	for _, ruling := range *judged.Verdict.Rulings {
		subtypes = append(subtypes, ruling.Subtype)
		require.NotNil(t, ruling.State, ruling.Subtype)
		require.NotNil(t, ruling.FailedForWhatIsNew, "the ruling says whether it failed for what is new: %s", ruling.Subtype)
		assert.False(t, *ruling.FailedForWhatIsNew, ruling.Subtype)
	}
	assert.Contains(t, subtypes, "tests")
}

func TestFinalizeCaseFile_ATestsValueItDoesNotKnowReturns400ToTheOutdatedCLI(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())

	for _, tests := range []gen.FinalizeCaseFileRequestTests{"", "green"} {
		resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
			Id:   httpx.ParseUUIDOrZero(cfID),
			Body: &gen.FinalizeCaseFileRequest{Tests: tests},
		})

		require.NoError(t, err)
		bad, ok := resp.(gen.FinalizeCaseFile400JSONResponse)
		require.True(t, ok, "expected 400, got %T", resp)
		assert.Contains(t, bad.Title, "judges the run itself")
		assert.Contains(t, bad.Title, "update the gavel CLI")
	}
}

func TestFinalizeCaseFile_ACoverageGapItDoesNotKnowReturns400(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	gap := gen.FinalizeCaseFileRequestCoverageGap("sunspots")

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(cfID),
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed, CoverageGap: &gap},
	})

	require.NoError(t, err)
	assert.IsType(t, gen.FinalizeCaseFile400JSONResponse{}, resp)
}

func TestIngestCaseFileEvidence_ToolExecutionFailures(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	bridge := gen.IngestToolFailureProvenance("bridge")

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.ToolExecution,
			Source:      "bazel",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			ToolExecution: &gen.IngestToolExecution{Failures: []gen.IngestToolFailure{
				{Tool: "bazel", Reason: "some targets failed to build", Degraded: false, Provenance: &bridge},
			}},
		},
	})

	require.NoError(t, err)
	assert.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)

	finalized, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(cfID),
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Passed},
	})
	require.NoError(t, err)
	judged, ok := finalized.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "expected 200, got %T", finalized)
	assert.Equal(t, gen.Fail, judged.Verdict.Outcome, "a tool failure makes the analysis incomplete")
}

func TestListFindings_PassesTheFingerprintFilterToTheFinder(t *testing.T) {
	finder := &fakeFindingFinder{items: []findinglist.FindingView{testFindingView()}, total: 1}
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{}, finder, &fakeProjectIDs{})
	fingerprint := "fp-wanted"

	resp, err := handler.ListFindings(authContext(), gen.ListFindingsRequestObject{
		Params: gen.ListFindingsParams{Fingerprint: &fingerprint},
	})

	require.NoError(t, err)
	_, ok := resp.(gen.ListFindings200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	assert.Equal(t, "fp-wanted", finder.filters.Fingerprint)
}

type failingBaselines struct {
	*memcf.BaselineRepository
	failing bool
}

func (f *failingBaselines) Save(ctx context.Context, toSave baseline.Baseline) error {
	if f.failing {
		return errors.New("database is down")
	}
	if err := f.BaselineRepository.Save(ctx, toSave); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func TestIngestCaseFileEvidence_ArchitectureViolationsKeepTheirLayers(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	domain, infrastructure := "domain", "infrastructure"

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.Architecture,
			Source:      "archtest",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Architecture: &gen.IngestArchitecture{
				Violations: []gen.IngestViolation{
					{Rule: "r", SourcePkg: "domain/order", TargetPkg: "infrastructure/db", SourceLayer: &domain, TargetLayer: &infrastructure, Message: "m"},
					{Rule: "r", SourcePkg: "domain", TargetPkg: "infrastructure", Message: "from an older client"},
				},
			},
		},
	})

	require.NoError(t, err)
	require.IsType(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	content, ok := stored.Evidences()[0].Content().(architecture.Content)
	require.True(t, ok)
	assert.Equal(t, "r:domain/order->infrastructure/db", content.Violations()[0].ID())
	assert.Equal(t, "r:domain:infrastructure", content.Violations()[1].ID())
}

func TestIngestCaseFileEvidence_AViolationWithOnlyOneLayerIsRefused(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	domain := "domain"

	resp, err := handler.IngestCaseFileEvidence(authContext(), gen.IngestCaseFileEvidenceRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID),
		Body: &gen.IngestEvidenceRequest{
			Subtype:     gen.Architecture,
			Source:      "archtest",
			CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Architecture: &gen.IngestArchitecture{
				Violations: []gen.IngestViolation{{Rule: "r", SourcePkg: "a", TargetPkg: "b", SourceLayer: &domain, Message: "m"}},
			},
		},
	})

	require.NoError(t, err)
	assert.NotEqual(t, gen.IngestCaseFileEvidence201JSONResponse{}, resp)
	assert.IsType(t, gen.IngestCaseFileEvidence400JSONResponse{}, resp)
}

func TestAKeyThatCannotExistIsAProjectThatIsNotFound(t *testing.T) {
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})

	listed, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{Key: "Not A Key"})
	require.NoError(t, err)
	assert.IsType(t, gen.ListProjectCaseFiles404JSONResponse{}, listed)

	baseline, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{Key: "Not A Key"})
	require.NoError(t, err)
	assert.IsType(t, gen.GetProjectBaseline404JSONResponse{}, baseline)
}

func TestFinalizeCaseFile_AnswersNullCoverageWhenNothingWasMeasured(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id:   httpx.ParseUUIDOrZero(cfID),
		Body: &gen.FinalizeCaseFileRequest{Tests: gen.Failed},
	})

	require.NoError(t, err)
	judged, ok := resp.(gen.FinalizeCaseFile200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	assert.Nil(t, judged.Counters.CoveragePercent)
	body, err := json.Marshal(judged.Counters)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"coverage_percent":null`)
}

func TestGetProjectBaseline_SaysFromWhichBranchItIs(t *testing.T) {
	jsonResp := getBaselineResponse(t, standing.New(casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}}), standing.UnknownViolations(), standing.Unmeasured()))

	require.NotNil(t, jsonResp.Branch)
	assert.Equal(t, "main", *jsonResp.Branch)
}

func TestGetProjectBaseline_ABranchWithoutOneIsAnsweredFromTheReferenceBranch(t *testing.T) {
	projRepo := memproject.NewProjectRepository()
	project := seedProject(t, projRepo)
	baselines := memcf.NewBaselineRepository()
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	casefiletest.SeedBaseline(t, baselines, tenantID, project.ID(), "main", casefiletest.Standing([]string{"fp"}, nil))
	handler := casefile.New(casefile.Deps{
		GetBaseline: getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(baselines), &fakeProjectIDs{id: project.ID().String()}, memcf.LocalRegistry{}),
	})
	feature := "topic/y"

	resp, err := handler.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{Key: "core", Params: gen.GetProjectBaselineParams{Branch: &feature}})

	require.NoError(t, err)
	answered, ok := resp.(gen.GetProjectBaseline200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	require.NotNil(t, answered.Branch)
	assert.Equal(t, "main", *answered.Branch)
	assert.Equal(t, []string{"fp"}, answered.Fingerprints)
}

func TestTheCaseFilesSayWhetherAGateJudgedThem(t *testing.T) {
	summary := testCaseFileSummary()
	summary.JudgedByGate = true
	detail := testCaseFileDetail()
	detail.JudgedByGate = true
	handler := newQueryHandler(&fakeListFinder{items: []casefilelist.CaseFileSummary{summary, testCaseFileSummary()}, total: 2}, &fakeGetFinder{detail: detail}, &fakeFindingFinder{}, &fakeProjectIDs{})

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	listed, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{Params: gen.ListCaseFilesParams{ProjectId: &projectUUID}})
	require.NoError(t, err)
	items := listed.(gen.ListCaseFiles200JSONResponse).Items
	assert.True(t, items[0].JudgedByGate)
	assert.False(t, items[1].JudgedByGate)

	got, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")})
	require.NoError(t, err)
	assert.True(t, got.(gen.GetCaseFile200JSONResponse).JudgedByGate)
}

func TestFinalizeCaseFile_TheCaseFileKeepsWhatTheRunSaidItDidNotLookAt(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)
	left := []gen.NotLookedAt{{Source: "lint", Place: "pkg/skipped.go"}}

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID), Body: &gen.FinalizeCaseFileRequest{Tests: gen.NotRun, NotLookedAt: &left},
	})

	require.NoError(t, err)
	require.IsType(t, gen.FinalizeCaseFile200JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	require.Len(t, stored.NotLookedAt(), 1)
	place, _ := stored.NotLookedAt()[0].Place()
	assert.Equal(t, "pkg/skipped.go", place)
}

func TestFinalizeCaseFile_AClientThatDoesNotSayWhatItDidNotLookAtIsJudgedAsBefore(t *testing.T) {
	handler, cfRepo, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID), Body: &gen.FinalizeCaseFileRequest{Tests: gen.NotRun},
	})

	require.NoError(t, err)
	require.IsType(t, gen.FinalizeCaseFile200JSONResponse{}, resp)
	tenantID, err := tenant.ParseTenantID(testTenant)
	require.NoError(t, err)
	caseFileID, err := casefilevo.ParseCaseFileID(cfID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), tenantID, caseFileID)
	require.NoError(t, err)
	assert.Empty(t, stored.NotLookedAt())
}

func TestFinalizeCaseFile_APlaceThatIsNotAnOriginIsRefusedAndTheCaseFileIsNotJudged(t *testing.T) {
	cases := map[string]gen.NotLookedAt{
		"without a source": {Source: "", Place: "a.go"},
		"without a place":  {Source: "lint", Place: " "},
		"too long":         {Source: "lint", Place: strings.Repeat("a", 1025)},
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			handler, _, projRepo := newMutationHandler(t)
			p := seedProject(t, projRepo)
			cfID := createCaseFileViaHandler(t, handler, p.ID().String())
			ingestNoFindings(t, handler, cfID)

			resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
				Id: httpx.ParseUUIDOrZero(cfID), Body: &gen.FinalizeCaseFileRequest{Tests: gen.NotRun, NotLookedAt: &[]gen.NotLookedAt{entry}},
			})

			require.NoError(t, err)
			refused, ok := resp.(gen.FinalizeCaseFile400JSONResponse)
			require.True(t, ok, "expected 400 response, got %T", resp)
			assert.Contains(t, refused.Title, "not_looked_at")
		})
	}
}

func TestFinalizeCaseFile_MoreThanTheLimitOfPlacesIsRefused(t *testing.T) {
	handler, _, projRepo := newMutationHandler(t)
	p := seedProject(t, projRepo)
	cfID := createCaseFileViaHandler(t, handler, p.ID().String())
	ingestNoFindings(t, handler, cfID)
	tooMany := make([]gen.NotLookedAt, finalize.MaxNotLookedAt+1)
	for index := range tooMany {
		tooMany[index] = gen.NotLookedAt{Source: "lint", Place: "a.go"}
	}

	resp, err := handler.FinalizeCaseFile(authContext(), gen.FinalizeCaseFileRequestObject{
		Id: httpx.ParseUUIDOrZero(cfID), Body: &gen.FinalizeCaseFileRequest{Tests: gen.NotRun, NotLookedAt: &tooMany},
	})

	require.NoError(t, err)
	refused, ok := resp.(gen.FinalizeCaseFile400JSONResponse)
	require.True(t, ok, "expected 400 response, got %T", resp)
	assert.Contains(t, refused.Title, "at most")
}
