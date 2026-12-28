package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	mempleading "github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	pleading "github.com/usegavel/gavel/core/pleading/userinterface/api"
)

func newTestHandler(listFinder *fakeListFinder, getFinder *fakeGetFinder, projectIDs *fakeProjectIDs) *pleading.Handler {
	return newTestHandlerWithRuns(listFinder, getFinder, projectIDs, judgedRuns{judged: true})
}

func newTestHandlerWithRuns(listFinder *fakeListFinder, getFinder *fakeGetFinder, projectIDs *fakeProjectIDs, runs judgedRuns) *pleading.Handler {
	repo := mempleading.NewPleadingRepository()
	keys := fakeKeys{}
	return pleading.New(pleading.Deps{
		ListPleadings: pleadinglist.NewHandler(listFinder, listFinder, listFinder, keys, projectIDs),
		GetPleading:   pleadingget.NewHandler(getFinder, getFinder, keys),
		FilePleading:  pleadingfile.NewHandler(repo, runs, projectIDs),
	})
}

func TestListPleadings_ReturnsItems(t *testing.T) {
	summary := testPleadingSummary()
	listFinder := &fakeListFinder{items: []pleadinglist.PleadingSummary{summary}, total: 1}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, &fakeProjectIDs{})

	resp, err := handler.ListPleadings(authContext(), gen.ListPleadingsRequestObject{Params: gen.ListPleadingsParams{}})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListPleadings200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, int32(42), jsonResp.Items[0].Number)
	assert.Equal(t, "Add login feature", jsonResp.Items[0].Title)
	assert.Equal(t, "dev@example.com", jsonResp.Items[0].Petitioner)
	assert.Equal(t, "feat/login", jsonResp.Items[0].SourceBranch)
	assert.Equal(t, "main", jsonResp.Items[0].TargetBranch)
	assert.Equal(t, "abc123", jsonResp.Items[0].CommitSha)
	assert.Equal(t, "core", jsonResp.Items[0].ProjectKey)
	assert.Nil(t, jsonResp.Items[0].CaseFileId, "no judged run is known")
}

func TestListPleadings_EmptyList(t *testing.T) {
	listFinder := &fakeListFinder{items: nil, total: 0}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, &fakeProjectIDs{})

	resp, err := handler.ListPleadings(authContext(), gen.ListPleadingsRequestObject{Params: gen.ListPleadingsParams{}})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListPleadings200JSONResponse)
	require.True(t, ok)
	assert.Empty(t, jsonResp.Items)
	assert.Nil(t, jsonResp.NextCursor)
}

func TestListPleadings_FinderError(t *testing.T) {
	listFinder := &fakeListFinder{err: errFake}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, &fakeProjectIDs{})

	resp, err := handler.ListPleadings(authContext(), gen.ListPleadingsRequestObject{Params: gen.ListPleadingsParams{}})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestGetPleading_ReturnsDetail(t *testing.T) {
	detail := testPleadingDetail()
	getFinder := &fakeGetFinder{detail: detail}
	handler := newTestHandler(&fakeListFinder{}, getFinder, &fakeProjectIDs{})

	resp, err := handler.GetPleading(authContext(), gen.GetPleadingRequestObject{
		Id: httpx.ParseUUIDOrZero("44444444-4444-4444-4444-444444444444"),
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetPleading200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	assert.Equal(t, int32(42), jsonResp.Number)
	assert.Equal(t, "Add login feature", jsonResp.Title)
	assert.Equal(t, "dev@example.com", jsonResp.Petitioner)
	assert.Equal(t, "feat/login", jsonResp.SourceBranch)
	assert.Equal(t, "main", jsonResp.TargetBranch)
	assert.Equal(t, "abc123", jsonResp.CommitSha)
	assert.Equal(t, "core", jsonResp.ProjectKey)
	require.NotNil(t, jsonResp.CaseFileId)
	assert.Equal(t, "55555555-5555-5555-5555-555555555555", jsonResp.CaseFileId.String())
}

func TestGetPleading_NotFoundReturns404(t *testing.T) {
	getFinder := &fakeGetFinder{err: errNotFound}
	handler := newTestHandler(&fakeListFinder{}, getFinder, &fakeProjectIDs{})

	resp, err := handler.GetPleading(authContext(), gen.GetPleadingRequestObject{
		Id: httpx.ParseUUIDOrZero("44444444-4444-4444-4444-444444444444"),
	})

	require.NoError(t, err)
	_, ok := resp.(gen.GetPleading404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestListProjectPleadings_ReturnsItems(t *testing.T) {
	summary := testPleadingSummary()
	listFinder := &fakeListFinder{items: []pleadinglist.PleadingSummary{summary}, total: 1}
	projectIDs := &fakeProjectIDs{id: testProjectID}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, projectIDs)

	resp, err := handler.ListProjectPleadings(authContext(), gen.ListProjectPleadingsRequestObject{Key: "core"})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjectPleadings200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	assert.Equal(t, int32(42), jsonResp.Items[0].Number)
	assert.Equal(t, "Add login feature", jsonResp.Items[0].Title)
}

func TestListProjectPleadings_ProjectNotFoundReturns404(t *testing.T) {
	projectIDs := &fakeProjectIDs{err: errNotFound}
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, projectIDs)

	resp, err := handler.ListProjectPleadings(authContext(), gen.ListProjectPleadingsRequestObject{Key: "missing"})

	require.NoError(t, err)
	_, ok := resp.(gen.ListProjectPleadings404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestFileProjectPleading_NilBodyReturns400(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeProjectIDs{})

	resp, err := handler.FileProjectPleading(authContext(), gen.FileProjectPleadingRequestObject{
		Key:  "core",
		Body: nil,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.FileProjectPleading400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestFileProjectPleading_ProjectNotFoundReturns404(t *testing.T) {
	projectIDs := &fakeProjectIDs{err: errNotFound}
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, projectIDs)

	body := gen.FilePleadingRequest{
		Number:       42,
		Title:        "Add login",
		Petitioner:   "dev@example.com",
		SourceBranch: "feat/login",
		TargetBranch: "main",
		CommitSha:    "abc123",
		RunBranch:    "feat/login",
	}
	resp, err := handler.FileProjectPleading(authContext(), gen.FileProjectPleadingRequestObject{
		Key:  "missing",
		Body: &body,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.FileProjectPleading404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestListPleadings_WithOptionalParams(t *testing.T) {
	summary := testPleadingSummary()
	listFinder := &fakeListFinder{items: []pleadinglist.PleadingSummary{summary}, total: 1}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, &fakeProjectIDs{})

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	gavelspace := "gavel"
	resp, err := handler.ListPleadings(authContext(), gen.ListPleadingsRequestObject{
		Params: gen.ListPleadingsParams{
			ProjectId:  &projectUUID,
			Gavelspace: &gavelspace,
		},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListPleadings200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
}

func TestGetPleading_FinderErrorReturnsError(t *testing.T) {
	getFinder := &fakeGetFinder{err: errFake}
	handler := newTestHandler(&fakeListFinder{}, getFinder, &fakeProjectIDs{})

	resp, err := handler.GetPleading(authContext(), gen.GetPleadingRequestObject{
		Id: httpx.ParseUUIDOrZero("44444444-4444-4444-4444-444444444444"),
	})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestFileProjectPleading_SuccessReturns201(t *testing.T) {
	projectIDs := &fakeProjectIDs{id: testProjectID}
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, projectIDs)

	body := gen.FilePleadingRequest{
		Number: 1, Title: "First PR", Petitioner: "alice@example.com",
		SourceBranch: "feat/one", TargetBranch: "main", CommitSha: "def456", RunBranch: "feat/one",
	}
	resp, err := handler.FileProjectPleading(authContext(), gen.FileProjectPleadingRequestObject{
		Key: "core", Body: &body,
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.FileProjectPleading201JSONResponse)
	require.True(t, ok, "expected 201 response, got %T", resp)
	assert.NotEqual(t, httpx.ParseUUIDOrZero("00000000-0000-0000-0000-000000000000"), jsonResp.PleadingId)
}

func TestFileProjectPleading_InvalidCommandReturns400(t *testing.T) {
	projectIDs := &fakeProjectIDs{id: testProjectID}
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, projectIDs)

	body := gen.FilePleadingRequest{
		Number: 0, Title: "", Petitioner: "",
		SourceBranch: "", TargetBranch: "", CommitSha: "", RunBranch: "",
	}
	resp, err := handler.FileProjectPleading(authContext(), gen.FileProjectPleadingRequestObject{
		Key: "core", Body: &body,
	})

	require.NoError(t, err)
	_, ok := resp.(gen.FileProjectPleading400JSONResponse)
	assert.True(t, ok, "expected 400 response, got %T", resp)
}

func TestListProjectPleadings_AsksTheProjectsOnlyForItsOwn(t *testing.T) {
	summary := testPleadingSummary()
	listFinder := &fakeListFinder{items: []pleadinglist.PleadingSummary{summary}, total: 1}
	projectIDs := &fakeProjectIDs{id: testProjectID}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, projectIDs)

	resp, err := handler.ListProjectPleadings(authContext(), gen.ListProjectPleadingsRequestObject{
		Key:    "core",
		Params: gen.ListProjectPleadingsParams{},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListProjectPleadings200JSONResponse)
	require.True(t, ok, "expected 200 JSON response, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
}

func TestListProjectPleadings_FinderErrorReturnsError(t *testing.T) {
	listFinder := &fakeListFinder{err: errFake}
	projectIDs := &fakeProjectIDs{id: testProjectID}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, projectIDs)

	resp, err := handler.ListProjectPleadings(authContext(), gen.ListProjectPleadingsRequestObject{Key: "core"})

	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestListPleadings_WithGateResult(t *testing.T) {
	summary := testPleadingSummary()
	listFinder := &fakeListFinder{items: []pleadinglist.PleadingSummary{summary}, total: 1, gate: &pleadinglist.GateResult{Passed: true}}
	handler := newTestHandler(listFinder, &fakeGetFinder{}, &fakeProjectIDs{})

	projectUUID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")
	resp, err := handler.ListPleadings(authContext(), gen.ListPleadingsRequestObject{
		Params: gen.ListPleadingsParams{ProjectId: &projectUUID},
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.ListPleadings200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	require.Len(t, jsonResp.Items, 1)
	require.NotNil(t, jsonResp.Items[0].GateResult)
	assert.True(t, jsonResp.Items[0].GateResult.Passed)
	assert.Nil(t, jsonResp.Items[0].GateResult.Conditions)
}

func TestGetPleading_WithGateResult(t *testing.T) {
	getFinder := &fakeGetFinder{detail: testPleadingDetail(), gate: testGate()}
	handler := newTestHandler(&fakeListFinder{}, getFinder, &fakeProjectIDs{})

	resp, err := handler.GetPleading(authContext(), gen.GetPleadingRequestObject{
		Id: httpx.ParseUUIDOrZero("44444444-4444-4444-4444-444444444444"),
	})

	require.NoError(t, err)
	jsonResp, ok := resp.(gen.GetPleading200JSONResponse)
	require.True(t, ok, "expected 200, got %T", resp)
	require.NotNil(t, jsonResp.GateResult)
	assert.True(t, jsonResp.GateResult.Passed)
	require.NotNil(t, jsonResp.GateResult.Conditions)
	assert.Len(t, *jsonResp.GateResult.Conditions, 1)
}

func validBody() gen.FilePleadingRequest {
	return gen.FilePleadingRequest{
		Number: 42, Title: "Add login", Petitioner: "dev@example.com",
		SourceBranch: "feat/login", TargetBranch: "main", CommitSha: "abc123", RunBranch: "feat/login",
	}
}

func fileWith(t *testing.T, handler *pleading.Handler, body gen.FilePleadingRequest) gen.FileProjectPleadingResponseObject {
	t.Helper()
	resp, err := handler.FileProjectPleading(authContext(), gen.FileProjectPleadingRequestObject{Key: "core", Body: &body})
	require.NoError(t, err)
	return resp
}

func TestFileProjectPleading_FilingTheSameNumberAgainAnswers200WithTheSameStoredId(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeProjectIDs{id: testProjectID})

	first, ok := fileWith(t, handler, validBody()).(gen.FileProjectPleading201JSONResponse)
	require.True(t, ok)
	changed := validBody()
	changed.Title = "Add login and logout"
	second, ok := fileWith(t, handler, changed).(gen.FileProjectPleading200JSONResponse)
	require.True(t, ok, "amending answers 200")

	assert.Equal(t, first.PleadingId, second.PleadingId)
}

func TestFileProjectPleading_WithoutAJudgedRunAnswers409WithTheReason(t *testing.T) {
	handler := newTestHandlerWithRuns(&fakeListFinder{}, &fakeGetFinder{}, &fakeProjectIDs{id: testProjectID}, judgedRuns{judged: false})

	resp, ok := fileWith(t, handler, validBody()).(gen.FileProjectPleading409JSONResponse)

	require.True(t, ok)
	assert.Equal(t, int32(409), resp.Status)
	assert.Contains(t, resp.Title, "no judged run of commit abc123 on branch feat/login: ")
}

func TestFileProjectPleading_SaysWhatIsWrongWithTheTextOfTheDomainAlone(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeProjectIDs{id: testProjectID})
	tests := []struct {
		name   string
		change func(*gen.FilePleadingRequest)
		want   string
	}{
		{"title", func(body *gen.FilePleadingRequest) { body.Title = " " }, "invalid pleading: title must not be empty"},
		{"number", func(body *gen.FilePleadingRequest) { body.Number = 0 }, "invalid pleading: number must be from 1 to 2147483647, got 0"},
		{"control character in the run branch", func(body *gen.FilePleadingRequest) { body.RunBranch = "fea\nture" }, "run branch: "},
		{"HEAD as the source branch", func(body *gen.FilePleadingRequest) { body.SourceBranch = "HEAD" }, "source branch: "},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			body := validBody()
			tcase.change(&body)

			resp, ok := fileWith(t, handler, body).(gen.FileProjectPleading400JSONResponse)

			require.True(t, ok)
			assert.Contains(t, resp.Title, tcase.want)
			assert.NotContains(t, resp.Title, "invalid file pleading command")
		})
	}
}

func TestFileProjectPleading_ARunRecordedUnderHEADCanStandBehindAPullRequest(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeProjectIDs{id: testProjectID})
	body := validBody()
	body.RunBranch = "HEAD"

	_, ok := fileWith(t, handler, body).(gen.FileProjectPleading201JSONResponse)

	require.True(t, ok)
}

func TestListProjectPleadings_AKeyThatCannotExistReturns404(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeProjectIDs{id: testProjectID})

	resp, err := handler.ListProjectPleadings(authContext(), gen.ListProjectPleadingsRequestObject{Key: "Not A Key"})

	require.NoError(t, err)
	_, ok := resp.(gen.ListProjectPleadings404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}

func TestFileProjectPleading_AKeyThatCannotExistReturns404(t *testing.T) {
	handler := newTestHandler(&fakeListFinder{}, &fakeGetFinder{}, &fakeProjectIDs{id: testProjectID})
	body := validBody()

	resp, err := handler.FileProjectPleading(authContext(), gen.FileProjectPleadingRequestObject{Key: "Not A Key", Body: &body})

	require.NoError(t, err)
	_, ok := resp.(gen.FileProjectPleading404JSONResponse)
	assert.True(t, ok, "expected 404 response, got %T", resp)
}
