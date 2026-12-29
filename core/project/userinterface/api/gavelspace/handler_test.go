package gavelspace_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	gscreate "github.com/usegavel/gavel/core/project/application/gavelspace/create"
	gsdeclare "github.com/usegavel/gavel/core/project/application/gavelspace/declare"
	gsdelete "github.com/usegavel/gavel/core/project/application/gavelspace/deletegavelspace"
	gsget "github.com/usegavel/gavel/core/project/application/gavelspace/get"
	gslist "github.com/usegavel/gavel/core/project/application/gavelspace/list"
	gsregisterproject "github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
	gsremoveproject "github.com/usegavel/gavel/core/project/application/gavelspace/removeproject"
	"github.com/usegavel/gavel/core/project/application/getid"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspace "github.com/usegavel/gavel/core/project/userinterface/api/gavelspace"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))

type world struct {
	repo     *projecttest.GavelspaceRepository
	projects *projecttest.KnownProjects
	handler  *gavelspace.Handler
}

func newWorld(listFinder *fakeListFinder, getFinder *fakeGetFinder) world {
	repo := projecttest.NewGavelspaceRepository()
	projects := projecttest.NewKnownProjects()
	return world{repo: repo, projects: projects, handler: gavelspace.New(gavelspace.Deps{
		ListGavelspaces:           gslist.NewHandler(listFinder),
		CreateGavelspace:          gscreate.NewHandler(repo),
		GetGavelspace:             gsget.NewHandler(getFinder, getFinder.summaries()),
		DeleteGavelspace:          gsdelete.NewHandler(repo),
		DeclareGavelspace:         gsdeclare.NewHandler(repo, getid.NewHandler(projects)),
		RegisterGavelspaceProject: gsregisterproject.NewHandler(repo, getkeys.NewHandler(projects)),
		RemoveGavelspaceProject:   gsremoveproject.NewHandler(repo),
	})}
}

func newTestHandler(listFinder *fakeListFinder, getFinder *fakeGetFinder) *gavelspace.Handler {
	return newWorld(listFinder, getFinder).handler
}

func (w world) knownProject(key string) projectvo.ProjectID {
	id := projectvo.NewProjectID(uuid.New())
	w.projects.Know(key, id)
	return id
}

func problemTitle(t *testing.T, response any) (int32, string) {
	t.Helper()
	switch typed := response.(type) {
	case gen.CreateGavelspace409JSONResponse:
		return typed.Status, typed.Title
	case gen.RegisterGavelspaceProject404JSONResponse:
		return typed.Status, typed.Title
	case gen.RegisterGavelspaceProject409JSONResponse:
		return typed.Status, typed.Title
	case gen.DeclareGavelspace404JSONResponse:
		return typed.Status, typed.Title
	case gen.DeclareGavelspace409JSONResponse:
		return typed.Status, typed.Title
	}
	require.Failf(t, "not a problem", "%T", response)
	return 0, ""
}

func TestListGavelspaces_ReturnsItems(t *testing.T) {
	listFinder := &fakeListFinder{items: []gslist.GavelspaceSummary{testSummary()}, total: 1}
	handler := newTestHandler(listFinder, &fakeGetFinder{})

	resp, err := handler.ListGavelspaces(authContext(), gen.ListGavelspacesRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListGavelspaces200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, "gavel", jsonResp.Items[0].Name)
	assert.Equal(t, int32(3), jsonResp.Items[0].ProjectCount)
}

func TestListGavelspaces_EmptyList(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	resp, err := handler.ListGavelspaces(authContext(), gen.ListGavelspacesRequestObject{})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListGavelspaces200JSONResponse)
	require.True(t, ok)
	assert.Empty(t, jsonResp.Items)
	assert.Nil(t, jsonResp.NextCursor)
}

func TestListGavelspaces_FinderError(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{err: errFake}, &fakeGetFinder{})

	resp, err := handler.ListGavelspaces(authContext(), gen.ListGavelspacesRequestObject{})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestGetGavelspace_ReturnsDetail(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{detail: testDetail()})

	resp, err := handler.GetGavelspace(authContext(), gen.GetGavelspaceRequestObject{Name: "gavel"})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetGavelspace200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Equal(t, "gavel", jsonResp.Name)
	require.Len(t, jsonResp.Projects, 1)
	assert.Equal(t, "core", jsonResp.Projects[0].Key)
	assert.Equal(t, "pass", jsonResp.Projects[0].LatestVerdict)
	assert.True(t, jsonResp.Projects[0].JudgedByGate)
	assert.Equal(t, "trunk", jsonResp.Projects[0].DefaultBranch)
}

func TestGetGavelspace_SaysWhichBranchTheVerdictOfAProjectIsOfWhenItIsAFormerOne(t *testing.T) {
	detail := testDetail()
	detail.Projects[0].AnalysedBranch = "master"
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{detail: detail})

	resp, err := handler.GetGavelspace(authContext(), gen.GetGavelspaceRequestObject{Name: "gavel"})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetGavelspace200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.NotNil(t, jsonResp.Projects[0].AnalysedBranch)
	assert.Equal(t, "master", *jsonResp.Projects[0].AnalysedBranch)
}

func TestGetGavelspace_NotFoundReturns404WithTheText(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{err: errNotFound})

	resp, err := handler.GetGavelspace(authContext(), gen.GetGavelspaceRequestObject{Name: "missing"})

	require.NoError(t, err)
	notFound, ok := resp.(gen.GetGavelspace404JSONResponse)
	require.True(t, ok, "expected 404 response, got %T", resp)
	assert.Equal(t, "not found", notFound.Title)
}

func TestGetGavelspace_FinderErrorReturnsError(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{err: errFake})

	resp, err := handler.GetGavelspace(authContext(), gen.GetGavelspaceRequestObject{Name: "gavel"})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestCreateGavelspace_Success(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})

	body := gen.CreateGavelspaceRequest{Name: "test-gs"}
	resp, err := world.handler.CreateGavelspace(authContext(), gen.CreateGavelspaceRequestObject{Body: &body})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.CreateGavelspace201JSONResponse)
	require.True(t, ok, "expected 201 JSON response, got %T", resp)
	assert.Equal(t, "test-gs", jsonResp.Name)
}

func TestCreateGavelspace_NilBody(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	resp, err := handler.CreateGavelspace(authContext(), gen.CreateGavelspaceRequestObject{Body: nil})

	require.NoError(t, err)
	assert.IsType(t, gen.CreateGavelspace400JSONResponse{}, resp)
}

func TestCreateGavelspace_InvalidNamesReturn400(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	for _, name := range []string{"", "  ", "line\nbreak", "..", "x\x1b[2J"} {
		body := gen.CreateGavelspaceRequest{Name: name}
		resp, err := handler.CreateGavelspace(authContext(), gen.CreateGavelspaceRequestObject{Body: &body})

		require.NoError(t, err)
		assert.IsType(t, gen.CreateGavelspace400JSONResponse{}, resp, "%q", name)
	}
}

func TestCreateGavelspace_ThatExistsIsAConflictWithTheDomainText(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.repo.Seed(t, testTenantID, "dup-gs", projectvo.NewProjectID(uuid.New()))

	body := gen.CreateGavelspaceRequest{Name: "dup-gs"}
	resp, err := world.handler.CreateGavelspace(authContext(), gen.CreateGavelspaceRequestObject{Body: &body})

	require.NoError(t, err)
	status, title := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusConflict), status)
	assert.Equal(t, "a gavelspace with that name already exists", title)
}

func TestCreateGavelspace_StoreFailureIsNotAClientError(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.repo.SaveErr = errFake

	body := gen.CreateGavelspaceRequest{Name: "x"}
	resp, err := world.handler.CreateGavelspace(authContext(), gen.CreateGavelspaceRequestObject{Body: &body})

	require.ErrorIs(t, err, errFake)
	assert.Nil(t, resp)
}

func TestRegisterGavelspaceProject_NilBody(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	resp, err := handler.RegisterGavelspaceProject(authContext(), gen.RegisterGavelspaceProjectRequestObject{Name: "gavel"})

	require.NoError(t, err)
	assert.IsType(t, gen.RegisterGavelspaceProject400JSONResponse{}, resp)
}

func TestRegisterGavelspaceProject_SuccessReturns204(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.repo.Seed(t, testTenantID, "test-reg")
	project := world.knownProject("core")

	body := gen.RegisterGavelspaceProjectRequest{ProjectId: project.UUID()}
	resp, err := world.handler.RegisterGavelspaceProject(authContext(), gen.RegisterGavelspaceProjectRequestObject{Name: "test-reg", Body: &body})

	require.NoError(t, err)
	assert.IsType(t, gen.RegisterGavelspaceProject204Response{}, resp)
}

func TestRegisterGavelspaceProject_GavelspaceNotFoundSaysSo(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	project := world.knownProject("core")

	body := gen.RegisterGavelspaceProjectRequest{ProjectId: project.UUID()}
	resp, err := world.handler.RegisterGavelspaceProject(authContext(), gen.RegisterGavelspaceProjectRequestObject{Name: "missing", Body: &body})

	require.NoError(t, err)
	status, title := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusNotFound), status)
	assert.Equal(t, "gavelspace not found", title)
}

func TestRegisterGavelspaceProject_ProjectOfAnotherOrganizationHasItsOwnText(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.repo.Seed(t, testTenantID, "test-reg")

	body := gen.RegisterGavelspaceProjectRequest{ProjectId: uuid.New()}
	resp, err := world.handler.RegisterGavelspaceProject(authContext(), gen.RegisterGavelspaceProjectRequestObject{Name: "test-reg", Body: &body})

	require.NoError(t, err)
	status, title := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusNotFound), status)
	assert.Equal(t, "the project does not exist in this organization", title)
}

func TestRegisterGavelspaceProject_ProjectAlreadyThereReturns409(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	project := world.knownProject("core")
	world.repo.Seed(t, testTenantID, "dup-reg", project)

	body := gen.RegisterGavelspaceProjectRequest{ProjectId: project.UUID()}
	resp, err := world.handler.RegisterGavelspaceProject(authContext(), gen.RegisterGavelspaceProjectRequestObject{Name: "dup-reg", Body: &body})

	require.NoError(t, err)
	status, title := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusConflict), status)
	assert.Equal(t, "project is already in the gavelspace", title)
}

func TestRemoveGavelspaceProject_SuccessReturns204(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	project := world.knownProject("core")
	world.repo.Seed(t, testTenantID, "rm-test", project)

	resp, err := world.handler.RemoveGavelspaceProject(authContext(), gen.RemoveGavelspaceProjectRequestObject{Name: "rm-test", ProjectId: project.UUID()})

	require.NoError(t, err)
	assert.IsType(t, gen.RemoveGavelspaceProject204Response{}, resp)
}

func TestRemoveGavelspaceProject_NotFoundReturns404(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	resp, err := handler.RemoveGavelspaceProject(authContext(), gen.RemoveGavelspaceProjectRequestObject{
		Name:      "gavel",
		ProjectId: httpx.ParseUUIDOrZero("00000000-0000-0000-0000-000000000001"),
	})

	require.NoError(t, err)
	notFound, ok := resp.(gen.RemoveGavelspaceProject404JSONResponse)
	require.True(t, ok, "expected 404 response, got %T", resp)
	assert.Equal(t, "gavelspace not found", notFound.Title)
}

func TestRemoveGavelspaceProject_ProjectNotInTheGavelspaceReturns404WithItsText(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.repo.Seed(t, testTenantID, "rm-test")

	resp, err := world.handler.RemoveGavelspaceProject(authContext(), gen.RemoveGavelspaceProjectRequestObject{Name: "rm-test", ProjectId: uuid.New()})

	require.NoError(t, err)
	notFound, ok := resp.(gen.RemoveGavelspaceProject404JSONResponse)
	require.True(t, ok, "expected 404 response, got %T", resp)
	assert.Equal(t, "project is not in the gavelspace", notFound.Title)
}

func TestDeleteGavelspace_Returns204AndTheNameIsFreeAgain(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.repo.Seed(t, testTenantID, "doomed")

	resp, err := world.handler.DeleteGavelspace(authContext(), gen.DeleteGavelspaceRequestObject{Name: "doomed"})

	require.NoError(t, err)
	assert.IsType(t, gen.DeleteGavelspace204Response{}, resp)
	body := gen.CreateGavelspaceRequest{Name: "doomed"}
	again, err := world.handler.CreateGavelspace(authContext(), gen.CreateGavelspaceRequestObject{Body: &body})
	require.NoError(t, err)
	assert.IsType(t, gen.CreateGavelspace201JSONResponse{}, again)
}

func TestDeleteGavelspace_NotFoundReturns404WithTheDomainText(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	resp, err := handler.DeleteGavelspace(authContext(), gen.DeleteGavelspaceRequestObject{Name: "nowhere"})

	require.NoError(t, err)
	notFound, ok := resp.(gen.DeleteGavelspace404JSONResponse)
	require.True(t, ok, "expected 404 response, got %T", resp)
	assert.Equal(t, "gavelspace not found", notFound.Title)
}

func TestDeleteGavelspace_InvalidNameReturns400(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	resp, err := handler.DeleteGavelspace(authContext(), gen.DeleteGavelspaceRequestObject{Name: ".."})

	require.NoError(t, err)
	assert.IsType(t, gen.DeleteGavelspace400JSONResponse{}, resp)
}

func TestDeclareGavelspace_CreatesItAndAddsTheProjects(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.knownProject("core")
	world.knownProject("cli")

	body := gen.DeclareGavelspaceRequest{ProjectKeys: []string{"core", "cli"}}
	resp, err := world.handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "mono", Body: &body})

	require.NoError(t, err)
	declared, ok := resp.(gen.DeclareGavelspace200JSONResponse)
	require.True(t, ok, "expected 200 response, got %T", resp)
	assert.True(t, declared.Created)
	assert.Equal(t, []string{"core", "cli"}, declared.Added)
}

func TestDeclareGavelspace_AgainAddsNothingAndSaysAnEmptyList(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.knownProject("core")
	body := gen.DeclareGavelspaceRequest{ProjectKeys: []string{"core"}}
	_, err := world.handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "mono", Body: &body})
	require.NoError(t, err)

	resp, err := world.handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "mono", Body: &body})

	require.NoError(t, err)
	declared, ok := resp.(gen.DeclareGavelspace200JSONResponse)
	require.True(t, ok, "expected 200 response, got %T", resp)
	assert.False(t, declared.Created)
	assert.NotNil(t, declared.Added)
	assert.Empty(t, declared.Added)
}

func TestDeclareGavelspace_ProjectsThatDoNotExistAre404NamingThem(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	body := gen.DeclareGavelspaceRequest{ProjectKeys: []string{"ghost"}}
	resp, err := handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "mono", Body: &body})

	require.NoError(t, err)
	status, title := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusNotFound), status)
	assert.Equal(t, "these projects do not exist in this organization: ghost", title)
}

func TestDeclareGavelspace_WhatIsNotADeclarationIs400(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})

	resp, err := handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "mono"})
	require.NoError(t, err)
	assert.IsType(t, gen.DeclareGavelspace400JSONResponse{}, resp)

	for _, body := range []gen.DeclareGavelspaceRequest{{}, {ProjectKeys: []string{"Not A Key"}}} {
		resp, err = handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "mono", Body: &body})
		require.NoError(t, err)
		assert.IsType(t, gen.DeclareGavelspace400JSONResponse{}, resp)
	}
	resp, err = handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "..", Body: &gen.DeclareGavelspaceRequest{ProjectKeys: []string{"core"}}})
	require.NoError(t, err)
	assert.IsType(t, gen.DeclareGavelspace400JSONResponse{}, resp)
}

func TestDeclareGavelspace_ThatKeepsChangingIs409(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	world.knownProject("core")
	world.repo.Seed(t, testTenantID, "mono")
	world.repo.ConflictOnNextSaves(1000)

	body := gen.DeclareGavelspaceRequest{ProjectKeys: []string{"core"}}
	resp, err := world.handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "mono", Body: &body})

	require.NoError(t, err)
	status, _ := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusConflict), status)
}

func TestGavelspaceHandlersRejectUnauthenticated(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{})
	ctx := context.Background()

	listResp, err := handler.ListGavelspaces(ctx, gen.ListGavelspacesRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, gen.ListGavelspaces401JSONResponse{}, listResp)

	createResp, err := handler.CreateGavelspace(ctx, gen.CreateGavelspaceRequestObject{Body: &gen.CreateGavelspaceRequest{Name: "x"}})
	require.NoError(t, err)
	assert.IsType(t, gen.CreateGavelspace401JSONResponse{}, createResp)

	getResp, err := handler.GetGavelspace(ctx, gen.GetGavelspaceRequestObject{Name: "x"})
	require.NoError(t, err)
	assert.IsType(t, gen.GetGavelspace401JSONResponse{}, getResp)

	deleteResp, err := handler.DeleteGavelspace(ctx, gen.DeleteGavelspaceRequestObject{Name: "x"})
	require.NoError(t, err)
	assert.IsType(t, gen.DeleteGavelspace401JSONResponse{}, deleteResp)

	declareResp, err := handler.DeclareGavelspace(ctx, gen.DeclareGavelspaceRequestObject{Name: "x", Body: &gen.DeclareGavelspaceRequest{}})
	require.NoError(t, err)
	assert.IsType(t, gen.DeclareGavelspace401JSONResponse{}, declareResp)

	regResp, err := handler.RegisterGavelspaceProject(ctx, gen.RegisterGavelspaceProjectRequestObject{Name: "x", Body: &gen.RegisterGavelspaceProjectRequest{}})
	require.NoError(t, err)
	assert.IsType(t, gen.RegisterGavelspaceProject401JSONResponse{}, regResp)

	rmResp, err := handler.RemoveGavelspaceProject(ctx, gen.RemoveGavelspaceProjectRequestObject{Name: "x"})
	require.NoError(t, err)
	assert.IsType(t, gen.RemoveGavelspaceProject401JSONResponse{}, rmResp)
}

func TestDeclareGavelspace_AProjectOfAnotherGavelspaceIs409NamingItByItsKey(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	core := world.knownProject("core")
	world.repo.Seed(t, testTenantID, "shop", core)

	body := gen.DeclareGavelspaceRequest{ProjectKeys: []string{"core"}}
	resp, err := world.handler.DeclareGavelspace(authContext(), gen.DeclareGavelspaceRequestObject{Name: "backend", Body: &body})

	require.NoError(t, err)
	status, title := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusConflict), status)
	assert.Equal(t, "the project core belongs to the gavelspace shop", title)
}

func TestRegisterGavelspaceProject_AProjectOfAnotherGavelspaceIs409WithoutItsId(t *testing.T) {
	world := newWorld(&fakeListFinder{}, &fakeGetFinder{})
	core := world.knownProject("core")
	world.repo.Seed(t, testTenantID, "shop", core)
	world.repo.Seed(t, testTenantID, "backend")

	body := gen.RegisterGavelspaceProjectRequest{ProjectId: core.UUID()}
	resp, err := world.handler.RegisterGavelspaceProject(authContext(), gen.RegisterGavelspaceProjectRequestObject{Name: "backend", Body: &body})

	require.NoError(t, err)
	status, title := problemTitle(t, resp)
	assert.Equal(t, int32(http.StatusConflict), status)
	assert.Equal(t, "that project belongs to the gavelspace shop", title)
}

func TestNewPanicsWhenAHandlerIsMissing(t *testing.T) {
	complete := func() gavelspace.Deps {
		repo := projecttest.NewGavelspaceRepository()
		projects := projecttest.NewKnownProjects()
		return gavelspace.Deps{
			ListGavelspaces:           gslist.NewHandler(&fakeListFinder{}),
			CreateGavelspace:          gscreate.NewHandler(repo),
			GetGavelspace:             gsget.NewHandler(&fakeGetFinder{}, (&fakeGetFinder{}).summaries()),
			DeleteGavelspace:          gsdelete.NewHandler(repo),
			DeclareGavelspace:         gsdeclare.NewHandler(repo, getid.NewHandler(projects)),
			RegisterGavelspaceProject: gsregisterproject.NewHandler(repo, getkeys.NewHandler(projects)),
			RemoveGavelspaceProject:   gsremoveproject.NewHandler(repo),
		}
	}
	assert.NotPanics(t, func() { gavelspace.New(complete()) })
	for name, without := range map[string]func(*gavelspace.Deps){
		"ListGavelspaces":           func(d *gavelspace.Deps) { d.ListGavelspaces = nil },
		"CreateGavelspace":          func(d *gavelspace.Deps) { d.CreateGavelspace = nil },
		"GetGavelspace":             func(d *gavelspace.Deps) { d.GetGavelspace = nil },
		"DeleteGavelspace":          func(d *gavelspace.Deps) { d.DeleteGavelspace = nil },
		"DeclareGavelspace":         func(d *gavelspace.Deps) { d.DeclareGavelspace = nil },
		"RegisterGavelspaceProject": func(d *gavelspace.Deps) { d.RegisterGavelspaceProject = nil },
		"RemoveGavelspaceProject":   func(d *gavelspace.Deps) { d.RemoveGavelspaceProject = nil },
	} {
		deps := complete()
		without(&deps)
		assert.Panics(t, func() { gavelspace.New(deps) }, name)
	}
}
