package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/casefile/application/runscope"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func TestTheListsOfCaseFilesPublishWhatTheRunLookedAt(t *testing.T) {
	summary := testCaseFileSummary()
	summary.Scope = &runscope.Scope{Pattern: "//backend/...", Excludes: []string{"//backend/gen/..."}}
	handler := newQueryHandler(&fakeListFinder{items: []casefilelist.CaseFileSummary{summary}, total: 1}, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{id: "11111111-1111-1111-1111-111111111111"})
	projectID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")

	all, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{Params: gen.ListCaseFilesParams{ProjectId: &projectID}})
	require.NoError(t, err)
	ofProject, err := handler.ListProjectCaseFiles(authContext(), gen.ListProjectCaseFilesRequestObject{Key: "core"})
	require.NoError(t, err)

	for _, items := range [][]gen.CaseFile{all.(gen.ListCaseFiles200JSONResponse).Items, ofProject.(gen.ListProjectCaseFiles200JSONResponse).Items} {
		require.Len(t, items, 1)
		require.NotNil(t, items[0].Scope)
		assert.Equal(t, "//backend/...", items[0].Scope.Pattern)
		require.NotNil(t, items[0].Scope.Excludes)
		assert.Equal(t, []string{"//backend/gen/..."}, *items[0].Scope.Excludes)
	}
}

func TestTheListsOfCaseFilesPublishNoScopeForARunThatDidNotSayIt(t *testing.T) {
	handler := newQueryHandler(&fakeListFinder{items: []casefilelist.CaseFileSummary{testCaseFileSummary()}, total: 1}, &fakeGetFinder{}, &fakeFindingFinder{}, &fakeProjectIDs{})
	projectID := httpx.ParseUUIDOrZero("11111111-1111-1111-1111-111111111111")

	resp, err := handler.ListCaseFiles(authContext(), gen.ListCaseFilesRequestObject{Params: gen.ListCaseFilesParams{ProjectId: &projectID}})

	require.NoError(t, err)
	assert.Nil(t, resp.(gen.ListCaseFiles200JSONResponse).Items[0].Scope)
}

func TestTheDetailOfACaseFilePublishesWhatTheRunLookedAt(t *testing.T) {
	detail := testCaseFileDetail()
	detail.Scope = &runscope.Scope{Pattern: "//backend/..."}
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{detail: detail}, &fakeFindingFinder{}, &fakeProjectIDs{})

	resp, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")})

	require.NoError(t, err)
	published := resp.(gen.GetCaseFile200JSONResponse)
	require.NotNil(t, published.Scope)
	assert.Equal(t, "//backend/...", published.Scope.Pattern)
	require.NotNil(t, published.Scope.Excludes)
	assert.Empty(t, *published.Scope.Excludes)
}

func TestTheDetailOfACaseFilePublishesNoScopeForARunThatDidNotSayIt(t *testing.T) {
	handler := newQueryHandler(&fakeListFinder{}, &fakeGetFinder{detail: testCaseFileDetail()}, &fakeFindingFinder{}, &fakeProjectIDs{})

	resp, err := handler.GetCaseFile(authContext(), gen.GetCaseFileRequestObject{Id: httpx.ParseUUIDOrZero("22222222-2222-2222-2222-222222222222")})

	require.NoError(t, err)
	assert.Nil(t, resp.(gen.GetCaseFile200JSONResponse).Scope)
}
