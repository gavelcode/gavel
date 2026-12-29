package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefile "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
)

func newHistoryHandler(finder *fakeHistoryFinder) *casefile.Handler {
	clock := func() time.Time { return time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC) }
	return casefile.New(casefile.Deps{
		FindingsHistory: findingshistory.NewHandler(finder, fakeGavelspaceProjects{}, fakeFollowedBranches{}, clock),
	})
}

func TestGetFindingsHistory_AnswersTheSevenDaysEndingTodayByDefault(t *testing.T) {
	handler := newHistoryHandler(&fakeHistoryFinder{})

	resp, err := handler.GetFindingsHistory(authContext(), gen.GetFindingsHistoryRequestObject{
		Params: gen.GetFindingsHistoryParams{Gavelspace: "core"},
	})

	require.NoError(t, err)
	answer, isOK := resp.(gen.GetFindingsHistory200JSONResponse)
	require.True(t, isOK, "expected 200 response, got %T", resp)
	require.Len(t, answer.Items, 7)
	assert.Equal(t, "2026-03-04", answer.Items[0].Day.Format(time.DateOnly))
	assert.Equal(t, "2026-03-10", answer.Items[6].Day.Format(time.DateOnly))
	require.NotNil(t, answer.Items[0].TotalFindings)
	assert.Equal(t, 1, *answer.Items[0].TotalFindings)
	require.NotNil(t, answer.Items[6].TotalFindings)
	assert.Equal(t, 7, *answer.Items[6].TotalFindings)
}

func TestGetFindingsHistory_SaysWhichFormerBranchesStandInOnADay(t *testing.T) {
	finder := &fakeHistoryFinder{former: map[int][]string{1: {"master"}}}

	resp, err := newHistoryHandler(finder).GetFindingsHistory(authContext(), gen.GetFindingsHistoryRequestObject{
		Params: gen.GetFindingsHistoryParams{Gavelspace: "core"},
	})

	require.NoError(t, err)
	answer, isOK := resp.(gen.GetFindingsHistory200JSONResponse)
	require.True(t, isOK, "expected 200 response, got %T", resp)
	assert.Nil(t, answer.Items[0].FormerBranches)
	require.NotNil(t, answer.Items[1].FormerBranches)
	assert.Equal(t, []string{"master"}, *answer.Items[1].FormerBranches)
}

func TestGetFindingsHistory_HonoursTheDaysRequested(t *testing.T) {
	handler := newHistoryHandler(&fakeHistoryFinder{})
	days := 90

	resp, err := handler.GetFindingsHistory(authContext(), gen.GetFindingsHistoryRequestObject{
		Params: gen.GetFindingsHistoryParams{Gavelspace: "core", Days: &days},
	})

	require.NoError(t, err)
	answer, isOK := resp.(gen.GetFindingsHistory200JSONResponse)
	require.True(t, isOK, "expected 200 response, got %T", resp)
	assert.Len(t, answer.Items, 90)
}

func TestGetFindingsHistory_AWindowOutsideOneToNinetyAnswers400(t *testing.T) {
	for _, days := range []int{0, -1, 91} {
		handler := newHistoryHandler(&fakeHistoryFinder{})

		resp, err := handler.GetFindingsHistory(authContext(), gen.GetFindingsHistoryRequestObject{
			Params: gen.GetFindingsHistoryParams{Gavelspace: "core", Days: &days},
		})

		require.NoError(t, err)
		bad, isBad := resp.(gen.GetFindingsHistory400JSONResponse)
		require.True(t, isBad, "days=%d: expected 400 response, got %T", days, resp)
		assert.Contains(t, bad.Title, "days")
	}
}

func TestGetFindingsHistory_ABlankGavelspaceAnswers400(t *testing.T) {
	handler := newHistoryHandler(&fakeHistoryFinder{})

	resp, err := handler.GetFindingsHistory(authContext(), gen.GetFindingsHistoryRequestObject{
		Params: gen.GetFindingsHistoryParams{Gavelspace: " "},
	})

	require.NoError(t, err)
	bad, isBad := resp.(gen.GetFindingsHistory400JSONResponse)
	require.True(t, isBad, "expected 400 response, got %T", resp)
	assert.Contains(t, bad.Title, "gavelspace")
}

func TestGetFindingsHistory_WithoutAPrincipalAnswers401(t *testing.T) {
	handler := newHistoryHandler(&fakeHistoryFinder{})

	resp, err := handler.GetFindingsHistory(context.Background(), gen.GetFindingsHistoryRequestObject{
		Params: gen.GetFindingsHistoryParams{Gavelspace: "core"},
	})

	require.NoError(t, err)
	_, isUnauthorized := resp.(gen.GetFindingsHistory401JSONResponse)
	assert.True(t, isUnauthorized, "expected 401 response, got %T", resp)
}
