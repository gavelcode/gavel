package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var projectID = uuid.NewString()

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name      string
		projectID string
		limit     int
		offset    int
		wantErr   bool
	}{
		{name: "validQuery", projectID: projectID, limit: 10, offset: 0, wantErr: false},
		{name: "emptyProjectID", projectID: "", limit: 10, offset: 0, wantErr: true},
		{name: "whitespaceProjectID", projectID: "  ", limit: 10, offset: 0, wantErr: true},
		{name: "zeroLimit", projectID: projectID, limit: 0, offset: 0, wantErr: true},
		{name: "negativeLimit", projectID: projectID, limit: -1, offset: 0, wantErr: true},
		{name: "negativeOffset", projectID: projectID, limit: 10, offset: -1, wantErr: true},
		{name: "validWithOffset", projectID: projectID, limit: 5, offset: 20, wantErr: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", testCase.projectID, "", testCase.limit, testCase.offset)
			if testCase.wantErr {
				assert.Error(t, err)
				assert.ErrorIs(t, err, list.ErrInvalidQuery)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.projectID, query.ProjectID().String())
			assert.Equal(t, testCase.limit, query.Limit())
			assert.Equal(t, testCase.offset, query.Offset())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { list.NewHandler(nil, &fakeGavelspaces{}) })
	assert.Panics(t, func() { list.NewHandler(&fakeCaseFileLister{}, nil) })
}

func TestExecuteReturnsResult(t *testing.T) {
	now := time.Now()
	coverage := 85.5
	expected := []list.CaseFileSummary{
		{
			ID:               "cf-1",
			ProjectID:        "proj-1",
			CommitSHA:        "abc123",
			Branch:           "main",
			StartedAt:        now,
			VerdictOutcome:   "pass",
			TotalFindings:    10,
			NewFindings:      2,
			ExistingFindings: 5,
			ResolvedFindings: 3,
			CoveragePercent:  &coverage,
			CreatedAt:        now,
		},
	}
	fake := &fakeCaseFileLister{items: expected, total: 42}
	h := list.NewHandler(fake, &fakeGavelspaces{})

	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", projectID, "", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, expected, result.Items)
	assert.Equal(t, 42, result.Total)
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("connection failed")
	fake := &fakeCaseFileLister{err: queryErr}
	h := list.NewHandler(fake, &fakeGavelspaces{})

	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", projectID, "", 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "", 10, 0)
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestExecuteFiltersByTheProjectsOfTheGavelspace(t *testing.T) {
	fake := &fakeCaseFileLister{total: 1}
	gavelspaces := &fakeGavelspaces{ids: map[string][]string{"gavel": {"p-1", "p-2"}}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "gavel", 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, gavelspaces).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"gavel"}, gavelspaces.asked)
	assert.Equal(t, []string{"p-1", "p-2"}, fake.inProjects)
}

func TestExecuteAnswersEmptyForAGavelspaceWithoutProjectsWithoutAskingTheFinder(t *testing.T) {
	fake := &fakeCaseFileLister{items: []list.CaseFileSummary{{ID: "cf-1"}}, total: 1}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "unknown", 10, 0)
	require.NoError(t, err)

	result, err := list.NewHandler(fake, &fakeGavelspaces{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, result.Total)
	assert.Zero(t, fake.calls)
}

func TestExecuteDoesNotAskForGavelspaceProjectsWithoutAGavelspace(t *testing.T) {
	fake := &fakeCaseFileLister{}
	gavelspaces := &fakeGavelspaces{}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", projectID, "", 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, gavelspaces).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, gavelspaces.asked)
	assert.Equal(t, projectID, fake.projectID.String())
	assert.Nil(t, fake.inProjects)
}

func TestExecutePropagatesAGavelspaceFailure(t *testing.T) {
	boom := errors.New("gavelspace down")
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "gavel", 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(&fakeCaseFileLister{}, &fakeGavelspaces{err: boom}).Execute(context.Background(), query)

	assert.ErrorIs(t, err, boom)
}
