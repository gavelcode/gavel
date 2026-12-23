package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/shared/domain/failure"

	"github.com/usegavel/gavel/core/pleading/application/list"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name      string
		projectID string
		status    string
		limit     int
		offset    int
		wantErr   bool
	}{
		{name: "validQuery", projectID: "proj-1", status: "open", limit: 10, offset: 0, wantErr: false},
		{name: "emptyProjectIDIsValid", projectID: "", status: "open", limit: 10, offset: 0, wantErr: false},
		{name: "emptyStatusIsValid", projectID: "proj-1", status: "", limit: 10, offset: 0, wantErr: false},
		{name: "zeroLimit", projectID: "proj-1", status: "open", limit: 0, offset: 0, wantErr: true},
		{name: "negativeLimit", projectID: "proj-1", status: "open", limit: -1, offset: 0, wantErr: true},
		{name: "negativeOffset", projectID: "proj-1", status: "open", limit: 10, offset: -1, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", testCase.projectID, testCase.status, "", testCase.limit, testCase.offset)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.projectID, query.ProjectID())
			assert.Equal(t, testCase.status, query.Status())
			assert.Equal(t, testCase.limit, query.Limit())
			assert.Equal(t, testCase.offset, query.Offset())
		})
	}
}

func newHandler(fake *fakePleadingLister, gavelspaces *fakeGavelspaces, verdicts *fakeVerdicts) *list.Handler {
	return list.NewHandler(fake, gavelspaces, verdicts)
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { list.NewHandler(nil, &fakeGavelspaces{}, &fakeVerdicts{}) })
	assert.Panics(t, func() { list.NewHandler(&fakePleadingLister{}, nil, &fakeVerdicts{}) })
	assert.Panics(t, func() { list.NewHandler(&fakePleadingLister{}, &fakeGavelspaces{}, nil) })
}

func TestExecuteAttachesTheVerdictOfTheCommitOfItsOwnProject(t *testing.T) {
	now := time.Now()
	fake := &fakePleadingLister{items: []list.PleadingSummary{
		{ID: "pr-1", ProjectID: "proj-1", Number: 42, Title: "Fix bug", CommitSHA: "abc123", Status: "open", CreatedAt: now, UpdatedAt: now},
		{ID: "pr-2", ProjectID: "proj-2", Number: 7, Title: "Other", CommitSHA: "abc123", Status: "open", CreatedAt: now, UpdatedAt: now},
		{ID: "pr-3", ProjectID: "proj-3", Number: 1, Title: "No analysis", CommitSHA: "def456", Status: "open", CreatedAt: now, UpdatedAt: now},
	}, total: 3}
	verdicts := &fakeVerdicts{byCommit: map[list.ProjectCommit]list.GateResult{
		{ProjectID: "proj-1", CommitSHA: "abc123"}: {Passed: true},
		{ProjectID: "proj-2", CommitSHA: "abc123"}: {Passed: false},
	}}
	h := newHandler(fake, &fakeGavelspaces{}, verdicts)
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "open", "", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 3, result.Total)
	require.Len(t, result.Items, 3)
	require.NotNil(t, result.Items[0].GateResult)
	assert.True(t, result.Items[0].GateResult.Passed)
	require.NotNil(t, result.Items[1].GateResult)
	assert.False(t, result.Items[1].GateResult.Passed)
	assert.Nil(t, result.Items[2].GateResult)
	assert.Equal(t, 1, verdicts.calls, "one question for the whole page")
	assert.ElementsMatch(t, []list.ProjectCommit{
		{ProjectID: "proj-1", CommitSHA: "abc123"},
		{ProjectID: "proj-2", CommitSHA: "abc123"},
		{ProjectID: "proj-3", CommitSHA: "def456"},
	}, verdicts.asked)
}

func TestExecuteDoesNotAskForVerdictsOfAnEmptyPage(t *testing.T) {
	verdicts := &fakeVerdicts{}
	h := newHandler(&fakePleadingLister{}, &fakeGavelspaces{}, verdicts)
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "", "", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, verdicts.calls)
}

func TestExecuteRestrictsTheListToTheProjectsOfTheGavelspace(t *testing.T) {
	fake := &fakePleadingLister{}
	gavelspaces := &fakeGavelspaces{ids: []string{"proj-1", "proj-2"}}
	h := newHandler(fake, gavelspaces, &fakeVerdicts{})
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "", "monorepo", 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "monorepo", gavelspaces.asked)
	assert.Equal(t, []string{"proj-1", "proj-2"}, fake.inProjects)
}

func TestExecuteAnswersAnEmptyListForAGavelspaceWithoutProjects(t *testing.T) {
	fake := &fakePleadingLister{items: []list.PleadingSummary{{ID: "pr-1"}}, total: 1}
	h := newHandler(fake, &fakeGavelspaces{}, &fakeVerdicts{})
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "", "unknown", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, result.Total)
	assert.Zero(t, fake.calls, "the pleadings are not read")
}

func TestExecuteDoesNotAskTheGavelspaceWhenNoneIsGiven(t *testing.T) {
	gavelspaces := &fakeGavelspaces{err: errors.New("must not be asked")}
	h := newHandler(&fakePleadingLister{}, gavelspaces, &fakeVerdicts{})
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "proj-1", "", "", 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	require.NoError(t, err)
}

func TestExecutePropagatesError(t *testing.T) {
	cause := errors.New("connection failed")
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "proj-1", "open", "monorepo", 10, 0)
	require.NoError(t, err)
	items := []list.PleadingSummary{{ID: "pr-1", ProjectID: "proj-1", CommitSHA: "abc"}}

	_, err = newHandler(&fakePleadingLister{err: cause}, &fakeGavelspaces{ids: []string{"proj-1"}}, &fakeVerdicts{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)

	_, err = newHandler(&fakePleadingLister{}, &fakeGavelspaces{err: cause}, &fakeVerdicts{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)

	_, err = newHandler(&fakePleadingLister{items: items, total: 1}, &fakeGavelspaces{ids: []string{"proj-1"}}, &fakeVerdicts{err: cause}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "verdicts")
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := list.NewQuery("22222222-2222-2222-2222-222222222222", "", "", "", 0, 0)
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}
