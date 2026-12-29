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
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var projectID = uuid.NewString()

const (
	firstProject  = "33333333-3333-3333-3333-333333333331"
	secondProject = "33333333-3333-3333-3333-333333333332"
)

func idsAsText(ids []projectvo.ProjectID) []string {
	text := make([]string, 0, len(ids))
	for _, id := range ids {
		text = append(text, id.String())
	}
	return text
}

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
			query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: testCase.projectID, Gavelspace: ""}, testCase.limit, testCase.offset)
			if testCase.wantErr {
				assert.Error(t, err)
				assert.ErrorIs(t, err, list.ErrInvalidQuery)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.projectID, query.Filters().ProjectID.String())
			assert.Equal(t, testCase.limit, query.Limit())
			assert.Equal(t, testCase.offset, query.Offset())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { list.NewHandler(nil, &fakeGavelspaces{}, &fakeProjects{}, everyProjectIsKnown()) })
	assert.Panics(t, func() { list.NewHandler(&fakeCaseFileLister{}, nil, &fakeProjects{}, everyProjectIsKnown()) })
	assert.Panics(t, func() { list.NewHandler(&fakeCaseFileLister{}, &fakeGavelspaces{}, nil, everyProjectIsKnown()) })
	assert.Panics(t, func() { list.NewHandler(&fakeCaseFileLister{}, &fakeGavelspaces{}, &fakeProjects{}, nil) })
}

func TestExecuteReturnsResult(t *testing.T) {
	now := time.Now()
	coverage := 85.5
	expected := []list.CaseFileSummary{
		{
			ID:               "cf-1",
			ProjectID:        firstProject,
			CommitSHA:        "abc123",
			Branch:           "main",
			StartedAt:        now,
			VerdictOutcome:   "pass",
			TotalFindings:    counted(10),
			NewFindings:      2,
			ExistingFindings: 5,
			ResolvedFindings: 3,
			CoveragePercent:  &coverage,
			CreatedAt:        now,
		},
	}
	fake := &fakeCaseFileLister{items: expected, total: 42}
	h := list.NewHandler(fake, &fakeGavelspaces{}, &fakeProjects{}, everyProjectIsKnown())

	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectID, Gavelspace: ""}, 10, 0)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	assert.Equal(t, expected[0].ID, result.Items[0].ID)
	assert.Equal(t, 42, result.Total)
}

func TestExecuteNamesTheProjectOfEachRunAskingOnceForEachProject(t *testing.T) {
	fake := &fakeCaseFileLister{
		items: []list.CaseFileSummary{{ID: "cf-1", ProjectID: firstProject}, {ID: "cf-2", ProjectID: secondProject}, {ID: "cf-3", ProjectID: firstProject}},
		total: 3,
	}
	keys := &fakeProjectKeys{known: map[string]string{firstProject: "core", secondProject: "web"}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: "", Gavelspace: "gavel"}, 10, 0)
	require.NoError(t, err)
	gavelspaces := &fakeGavelspaces{ids: map[string][]projectvo.ProjectID{"gavel": {projectvo.NewProjectID(uuid.MustParse(firstProject))}}}

	result, err := list.NewHandler(fake, gavelspaces, &fakeProjects{}, keys).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"core", "web", "core"}, []string{result.Items[0].ProjectKey, result.Items[1].ProjectKey, result.Items[2].ProjectKey})
	require.NotEmpty(t, keys.asked)
	assert.Equal(t, []string{firstProject, secondProject}, idsAsText(keys.asked[len(keys.asked)-1]))
}

func TestExecuteFailsWhenTheKeysOfTheProjectsOfTheRunsCannotBeRead(t *testing.T) {
	boom := errors.New("projects down")
	fake := &fakeCaseFileLister{items: []list.CaseFileSummary{{ID: "cf-1", ProjectID: firstProject}}, total: 1}
	gavelspaces := &fakeGavelspaces{ids: map[string][]projectvo.ProjectID{"gavel": {projectvo.NewProjectID(uuid.MustParse(firstProject))}}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{Gavelspace: "gavel"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, gavelspaces, &fakeProjects{}, &fakeProjectKeys{err: boom}).Execute(context.Background(), query)

	require.ErrorIs(t, err, boom)
	assert.ErrorContains(t, err, "project keys of the runs")
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("connection failed")
	fake := &fakeCaseFileLister{err: queryErr}
	h := list.NewHandler(fake, &fakeGavelspaces{}, &fakeProjects{}, everyProjectIsKnown())

	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectID, Gavelspace: ""}, 10, 0)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: "", Gavelspace: ""}, 10, 0)
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestExecuteFiltersByTheProjectsOfTheGavelspace(t *testing.T) {
	fake := &fakeCaseFileLister{total: 1}
	gavelspaces := &fakeGavelspaces{ids: map[string][]projectvo.ProjectID{"gavel": {projectvo.NewProjectID(uuid.MustParse(firstProject)), projectvo.NewProjectID(uuid.MustParse(secondProject))}}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: "", Gavelspace: "gavel"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, gavelspaces, &fakeProjects{}, everyProjectIsKnown()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"gavel"}, gavelspaces.asked)
	assert.Equal(t, []string{firstProject, secondProject}, idsAsText(fake.inProjects))
}

func TestExecuteAnswersEmptyForAGavelspaceWithoutProjectsWithoutAskingTheFinder(t *testing.T) {
	fake := &fakeCaseFileLister{items: []list.CaseFileSummary{{ID: "cf-1"}}, total: 1}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: "", Gavelspace: "unknown"}, 10, 0)
	require.NoError(t, err)

	result, err := list.NewHandler(fake, &fakeGavelspaces{}, &fakeProjects{}, everyProjectIsKnown()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Items)
	assert.Zero(t, result.Total)
	assert.Zero(t, fake.calls)
}

func TestExecuteDoesNotAskForGavelspaceProjectsWithoutAGavelspace(t *testing.T) {
	fake := &fakeCaseFileLister{}
	gavelspaces := &fakeGavelspaces{}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectID, Gavelspace: ""}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, gavelspaces, &fakeProjects{}, everyProjectIsKnown()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, gavelspaces.asked)
	assert.Equal(t, projectID, fake.projectID.String())
	assert.Nil(t, fake.inProjects)
}

func TestExecutePropagatesAGavelspaceFailure(t *testing.T) {
	boom := errors.New("gavelspace down")
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: "", Gavelspace: "gavel"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(&fakeCaseFileLister{}, &fakeGavelspaces{err: boom}, &fakeProjects{}, everyProjectIsKnown()).Execute(context.Background(), query)

	assert.ErrorIs(t, err, boom)
}

func TestExecuteAsksTheFinderForTheBranch(t *testing.T) {
	fake := &fakeCaseFileLister{}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectID, Branch: "trunk"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeProjects{}, everyProjectIsKnown()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "trunk", fake.branch)
}

func TestExecuteResolvesTheKeyOfTheProjectThroughTheContextThatOwnsIt(t *testing.T) {
	fake := &fakeCaseFileLister{total: 1}
	projects := &fakeProjects{id: projectvo.NewProjectID(uuid.MustParse(firstProject))}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectKey: "core"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, projects, everyProjectIsKnown()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"core"}, projects.asked)
	assert.Equal(t, firstProject, fake.projectID.String())
}

func TestExecuteOfAKeyThatDoesNotExistIsNotFoundAndAsksNothing(t *testing.T) {
	fake := &fakeCaseFileLister{}
	projects := &fakeProjects{err: failure.New("project not found", failure.NotFound)}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectKey: "ghost"}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, projects, everyProjectIsKnown()).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Equal(t, failure.NotFound, failure.Of(err))
	assert.Equal(t, 0, fake.calls)
}

func TestExecuteOfAProjectIdDoesNotResolveAnyKey(t *testing.T) {
	projects := &fakeProjects{}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectID}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(&fakeCaseFileLister{}, &fakeGavelspaces{}, projects, everyProjectIsKnown()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, projects.asked)
}

func TestNewQueryRefusesAProjectGivenByIdAndByKey(t *testing.T) {
	_, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: projectID, ProjectKey: "core"}, 10, 0)

	require.ErrorIs(t, err, list.ErrInvalidQuery)
}

func TestNewQueryOfAKeyThatCannotExistIsAProjectThatIsNotFound(t *testing.T) {
	_, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectKey: "Not A Key"}, 10, 0)

	require.ErrorIs(t, err, list.ErrUnknownProject)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteOfAProjectIdThatDoesNotExistIsNotFoundAndListsNothing(t *testing.T) {
	fake := &fakeCaseFileLister{items: []list.CaseFileSummary{{ID: "cf-1"}}, total: 1}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: firstProject}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeProjects{}, &fakeProjectKeys{known: map[string]string{secondProject: "web"}}).Execute(context.Background(), query)

	require.ErrorIs(t, err, list.ErrUnknownProject)
	assert.Equal(t, failure.NotFound, failure.Of(err))
	assert.Zero(t, fake.calls)
}

func TestExecuteOfAProjectIdThatExistsListsItsCaseFiles(t *testing.T) {
	fake := &fakeCaseFileLister{total: 1}
	keys := &fakeProjectKeys{known: map[string]string{firstProject: "core"}}
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: firstProject}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(fake, &fakeGavelspaces{}, &fakeProjects{}, keys).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, fake.calls)
	assert.Equal(t, []string{firstProject}, idsAsText(keys.asked[0]))
}

func TestExecutePropagatesAFailureToKnowTheProject(t *testing.T) {
	boom := errors.New("projects down")
	query, err := list.NewQuery("22222222-2222-2222-2222-222222222222", list.Criteria{ProjectID: firstProject}, 10, 0)
	require.NoError(t, err)

	_, err = list.NewHandler(&fakeCaseFileLister{}, &fakeGavelspaces{}, &fakeProjects{}, &fakeProjectKeys{err: boom}).Execute(context.Background(), query)

	require.ErrorIs(t, err, boom)
}

func counted(count int) *int { return &count }
