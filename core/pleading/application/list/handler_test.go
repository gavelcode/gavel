package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/application/list"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	testTenant = "22222222-2222-2222-2222-222222222222"
	projectOne = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1"
	projectTwo = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"
	projectNil = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name      string
		projectID string
		limit     int
		offset    int
		wantErr   bool
	}{
		{name: "validQuery", projectID: projectOne, limit: 10, offset: 0},
		{name: "emptyProjectIDIsValid", projectID: "", limit: 10, offset: 0},
		{name: "zeroLimit", projectID: projectOne, limit: 0, wantErr: true},
		{name: "negativeLimit", projectID: projectOne, limit: -1, wantErr: true},
		{name: "negativeOffset", projectID: projectOne, limit: 10, offset: -1, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := list.NewQuery(testTenant, testCase.projectID, "", testCase.limit, testCase.offset)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.projectID == "", query.ProjectID().IsZero())
			assert.Equal(t, testCase.limit, query.Limit())
			assert.Equal(t, testCase.offset, query.Offset())
		})
	}
}

func newHandler(fake *fakePleadingLister, gavelspaces *fakeGavelspaces, verdicts *fakeVerdicts) *list.Handler {
	return list.NewHandler(fake, gavelspaces, verdicts, &fakeKeys{byProject: map[string]string{projectOne: "one", projectTwo: "two", projectNil: "nil"}}, &fakeProjects{})
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { list.NewHandler(nil, &fakeGavelspaces{}, &fakeVerdicts{}, &fakeKeys{}, &fakeProjects{}) })
	assert.Panics(t, func() { list.NewHandler(&fakePleadingLister{}, nil, &fakeVerdicts{}, &fakeKeys{}, &fakeProjects{}) })
	assert.Panics(t, func() { list.NewHandler(&fakePleadingLister{}, &fakeGavelspaces{}, nil, &fakeKeys{}, &fakeProjects{}) })
	assert.Panics(t, func() {
		list.NewHandler(&fakePleadingLister{}, &fakeGavelspaces{}, &fakeVerdicts{}, nil, &fakeProjects{})
	})
	assert.Panics(t, func() { list.NewHandler(&fakePleadingLister{}, &fakeGavelspaces{}, &fakeVerdicts{}, &fakeKeys{}, nil) })
}

func TestExecuteAttachesTheVerdictOfTheRunOfEachPleadingAndTheCaseFileItCameFrom(t *testing.T) {
	now := time.Now()
	fake := &fakePleadingLister{items: []list.PleadingSummary{
		{ID: "pr-1", ProjectID: projectOne, Number: 42, Title: "Fix bug", CommitSHA: "abc123", RunBranch: "feature", FiledAt: now, AmendedAt: now},
		{ID: "pr-2", ProjectID: projectTwo, Number: 7, Title: "Other", CommitSHA: "abc123", RunBranch: "feature", FiledAt: now, AmendedAt: now},
		{ID: "pr-3", ProjectID: projectNil, Number: 1, Title: "Same commit, other branch", CommitSHA: "abc123", RunBranch: "other", FiledAt: now, AmendedAt: now},
	}, total: 3}
	verdicts := &fakeVerdicts{byRun: map[list.ProjectCommit]list.GateResult{
		{ProjectID: projectOne, CommitSHA: "abc123", Branch: "feature"}: {Passed: true, CaseFileID: "run-1"},
		{ProjectID: projectTwo, CommitSHA: "abc123", Branch: "feature"}: {Passed: false, CaseFileID: "run-2"},
		{ProjectID: projectNil, CommitSHA: "abc123", Branch: "main"}:    {Passed: true, CaseFileID: "run-main"},
	}}
	h := newHandler(fake, &fakeGavelspaces{}, verdicts)
	query, err := list.NewQuery(testTenant, "", "", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 3, result.Total)
	require.Len(t, result.Items, 3)
	require.NotNil(t, result.Items[0].GateResult)
	assert.True(t, result.Items[0].GateResult.Passed)
	assert.Equal(t, "run-1", result.Items[0].CaseFileID)
	require.NotNil(t, result.Items[1].GateResult)
	assert.False(t, result.Items[1].GateResult.Passed)
	assert.Equal(t, "run-2", result.Items[1].CaseFileID)
	assert.Nil(t, result.Items[2].GateResult, "the same commit judged on another branch says nothing about this one")
	assert.Empty(t, result.Items[2].CaseFileID)
	assert.Equal(t, 1, verdicts.calls, "one question for the whole page")
	assert.ElementsMatch(t, []list.ProjectCommit{
		{ProjectID: projectOne, CommitSHA: "abc123", Branch: "feature"},
		{ProjectID: projectTwo, CommitSHA: "abc123", Branch: "feature"},
		{ProjectID: projectNil, CommitSHA: "abc123", Branch: "other"},
	}, verdicts.asked)
}

func TestExecuteSaysTheKeyOfTheProjectOfEachPleadingWithOneQuestion(t *testing.T) {
	fake := &fakePleadingLister{items: []list.PleadingSummary{
		{ID: "pr-1", ProjectID: projectOne}, {ID: "pr-2", ProjectID: projectTwo}, {ID: "pr-3", ProjectID: projectOne},
	}, total: 3}
	keys := &fakeKeys{byProject: map[string]string{projectOne: "one", projectTwo: "two"}}
	h := list.NewHandler(fake, &fakeGavelspaces{}, &fakeVerdicts{}, keys, &fakeProjects{})
	query, err := list.NewQuery(testTenant, "", "", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"one", "two", "one"}, []string{result.Items[0].ProjectKey, result.Items[1].ProjectKey, result.Items[2].ProjectKey})
	assert.Equal(t, 1, keys.calls)
	assert.Equal(t, []string{projectOne, projectTwo}, keys.asked)
}

func TestExecuteDoesNotAskForVerdictsNorKeysOfAnEmptyPage(t *testing.T) {
	verdicts := &fakeVerdicts{}
	keys := &fakeKeys{}
	h := list.NewHandler(&fakePleadingLister{}, &fakeGavelspaces{}, verdicts, keys, &fakeProjects{})
	query, err := list.NewQuery(testTenant, "", "", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, verdicts.calls)
	assert.Zero(t, keys.calls)
}

func TestExecuteRestrictsTheListToTheProjectsOfTheGavelspace(t *testing.T) {
	fake := &fakePleadingLister{}
	gavelspaces := &fakeGavelspaces{ids: []projectvo.ProjectID{projectvo.NewProjectID(uuid.MustParse(projectOne)), projectvo.NewProjectID(uuid.MustParse(projectTwo))}}
	h := newHandler(fake, gavelspaces, &fakeVerdicts{})
	query, err := list.NewQuery(testTenant, "", "monorepo", 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "monorepo", gavelspaces.asked)
	assert.Equal(t, []string{projectOne, projectTwo}, projectIDStrings(fake.inProjects))
}

func TestExecuteAnswersAnEmptyListForAGavelspaceWithoutProjects(t *testing.T) {
	fake := &fakePleadingLister{items: []list.PleadingSummary{{ID: "pr-1"}}, total: 1}
	h := newHandler(fake, &fakeGavelspaces{}, &fakeVerdicts{})
	query, err := list.NewQuery(testTenant, "", "unknown", 10, 0)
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
	query, err := list.NewQuery(testTenant, projectOne, "", 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	require.NoError(t, err)
}

func TestExecuteSaysWhatFailedWhenSomethingItAsksIsDown(t *testing.T) {
	cause := errors.New("connection failed")
	query, err := list.NewQuery(testTenant, projectOne, "monorepo", 10, 0)
	require.NoError(t, err)
	items := []list.PleadingSummary{{ID: "pr-1", ProjectID: projectOne, CommitSHA: "abc", RunBranch: "feature"}}
	gavelspaces := &fakeGavelspaces{ids: []projectvo.ProjectID{projectvo.NewProjectID(uuid.MustParse(projectOne))}}
	keys := map[string]string{projectOne: "one"}

	_, err = newHandler(&fakePleadingLister{err: cause}, gavelspaces, &fakeVerdicts{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)

	_, err = newHandler(&fakePleadingLister{}, &fakeGavelspaces{err: cause}, &fakeVerdicts{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)

	_, err = list.NewHandler(&fakePleadingLister{items: items, total: 1}, gavelspaces, &fakeVerdicts{err: cause}, &fakeKeys{byProject: keys}, &fakeProjects{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "verdicts")

	_, err = list.NewHandler(&fakePleadingLister{items: items, total: 1}, gavelspaces, &fakeVerdicts{}, &fakeKeys{err: cause}, &fakeProjects{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "keys")
}

func TestExecuteDoesNotInventAKeyForAProjectThatHasNone(t *testing.T) {
	query, err := list.NewQuery(testTenant, "", "", 10, 0)
	require.NoError(t, err)
	fake := &fakePleadingLister{items: []list.PleadingSummary{{ID: "pr-1", ProjectID: projectOne}}, total: 1}

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeVerdicts{}, &fakeKeys{byProject: map[string]string{}}, &fakeProjects{}).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no key")
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := list.NewQuery(testTenant, "", "", 0, 0)
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func projectIDStrings(ids []projectvo.ProjectID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

func TestNewQueryByKeyRefusesWhatCannotBeAKeyAsAProjectThatDoesNotExist(t *testing.T) {
	_, err := list.NewQueryByKey(testTenant, "Not A Key", 10, 0)

	require.ErrorIs(t, err, list.ErrUnknownProject)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestNewQueryByKeyRefusesAnEmptyKey(t *testing.T) {
	_, err := list.NewQueryByKey(testTenant, " ", 10, 0)

	require.ErrorIs(t, err, list.ErrInvalidQuery)
}

func TestNewQueryByKeyKeepsTheLimits(t *testing.T) {
	_, err := list.NewQueryByKey(testTenant, "core", 0, 0)
	require.ErrorIs(t, err, list.ErrInvalidQuery)

	_, err = list.NewQueryByKey("", "core", 10, 0)
	require.ErrorIs(t, err, list.ErrInvalidQuery)
}

func TestExecuteListsTheProjectOfTheKeyGiven(t *testing.T) {
	fake := &fakePleadingLister{items: []list.PleadingSummary{{ID: "pr-1", ProjectID: projectOne}}, total: 1}
	projects := &fakeProjects{id: projectvo.NewProjectID(uuid.MustParse(projectOne))}
	h := list.NewHandler(fake, &fakeGavelspaces{}, &fakeVerdicts{}, &fakeKeys{byProject: map[string]string{projectOne: "core"}}, projects)
	query, err := list.NewQueryByKey(testTenant, "core", 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "core", projects.asked)
	assert.Equal(t, projectOne, fake.project.String())
	assert.Len(t, result.Items, 1)
}

func TestExecuteOfAProjectIDThatDoesNotExistSaysThatTheProjectWasNotFound(t *testing.T) {
	fake := &fakePleadingLister{}
	h := newHandler(fake, &fakeGavelspaces{}, &fakeVerdicts{})
	query, err := list.NewQuery(testTenant, "99999999-9999-9999-9999-999999999999", "", 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	require.ErrorIs(t, err, list.ErrUnknownProject)
	assert.Equal(t, failure.NotFound, failure.Of(err))
	assert.Zero(t, fake.calls)
}

func TestExecuteOfAKeyThatDoesNotExistSaysThatTheProjectWasNotFound(t *testing.T) {
	fake := &fakePleadingLister{}
	projects := &fakeProjects{err: failure.New("project not found", failure.NotFound)}
	h := list.NewHandler(fake, &fakeGavelspaces{}, &fakeVerdicts{}, &fakeKeys{}, projects)
	query, err := list.NewQueryByKey(testTenant, "core", 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	require.Error(t, err)
	assert.Equal(t, failure.NotFound, failure.Of(err))
	assert.Zero(t, fake.calls)
}
