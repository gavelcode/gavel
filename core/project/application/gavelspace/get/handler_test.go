package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/get"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "validName", input: "my-monorepo", wantErr: false},
		{name: "emptyName", input: "", wantErr: true},
		{name: "whitespaceName", input: "  ", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := get.NewQuery(testTenant, testCase.input)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.input, query.Name().String())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { get.NewHandler(nil, &fakeProjectRefs{}) })
	assert.Panics(t, func() { get.NewHandler(&fakeGavelspaceGetter{}, nil) })
}

func TestExecuteReturnsTheGavelspaceWithTheRefsOfItsProjectsAskedInOneCall(t *testing.T) {
	now := time.Now()
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "my-monorepo", ProjectIDs: []string{"p-1", "p-2"}, CreatedAt: now}}
	refs := &fakeProjectRefs{refs: []get.ProjectRefView{
		{ID: "p-1", Key: "backend", Name: "Backend Service", LatestVerdict: "pass"},
		{ID: "p-2", Key: "frontend", Name: "Frontend App", LatestVerdict: "fail"},
	}}
	h := get.NewHandler(fake, refs)

	query, err := get.NewQuery(testTenant, "my-monorepo")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "my-monorepo", result.Name)
	assert.Equal(t, now, result.CreatedAt)
	require.Len(t, result.Projects, 2)
	assert.Equal(t, "backend", result.Projects[0].Key)
	assert.Equal(t, "pass", result.Projects[0].LatestVerdict)
	assert.Equal(t, [][]string{{"p-1", "p-2"}}, refs.calls)
}

func TestExecuteDoesNotAskForProjectsWhenTheGavelspaceHasNone(t *testing.T) {
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "empty"}}
	refs := &fakeProjectRefs{}
	query, err := get.NewQuery(testTenant, "empty")
	require.NoError(t, err)

	result, err := get.NewHandler(fake, refs).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Projects)
	assert.Empty(t, refs.calls)
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("gavelspace not found")
	fake := &fakeGavelspaceGetter{err: queryErr}
	h := get.NewHandler(fake, &fakeProjectRefs{})

	query, err := get.NewQuery(testTenant, "missing-repo")
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestExecuteSaysThatTheProjectsOfTheGavelspaceCouldNotBeRead(t *testing.T) {
	refsErr := errors.New("boom")
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "mono", ProjectIDs: []string{"p-1"}}}
	query, err := get.NewQuery(testTenant, "mono")
	require.NoError(t, err)

	_, err = get.NewHandler(fake, &fakeProjectRefs{err: refsErr}).Execute(context.Background(), query)

	require.ErrorIs(t, err, refsErr)
	assert.Contains(t, err.Error(), "projects of gavelspace")
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := get.NewQuery(testTenant, "")
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewQueryRejectsEmptyTenant(t *testing.T) {
	_, err := get.NewQuery("", "my-monorepo")
	require.Error(t, err)
}

func TestNewQueryNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := get.NewQuery("not-a-uuid", "my-monorepo")

	require.ErrorIs(t, err, get.ErrInvalidQuery)
	assert.Equal(t, failure.Validation, failure.Of(err))
	assert.ErrorContains(t, err, "tenant id")
}

func TestAGavelspaceIsAskedForByTheNameTheCommandsKnowItBy(t *testing.T) {
	fake := &fakeGavelspaceGetter{result: &get.Record{Name: "backend"}}
	query, err := get.NewQuery(testTenant, " backend ")
	require.NoError(t, err)

	_, err = get.NewHandler(fake, &fakeProjectRefs{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"backend"}, fake.asked)
}

func TestNewQueryRefusesANameThatCannotBeAGavelspace(t *testing.T) {
	for _, name := range []string{"..", ".", "a\x00b", "a\nb"} {
		_, err := get.NewQuery(testTenant, name)
		assert.ErrorIs(t, err, get.ErrInvalidQuery, "%q", name)
	}
}
