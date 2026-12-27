package affectedtargets_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/affectedtargets"
)

type fakeFinder struct {
	targets    []string
	incomplete string
	err        error
	workspace  string
	files      []string
}

func (f *fakeFinder) FindAffectedTargets(_ context.Context, workspace string, files []string, _ string) ([]string, string, error) {
	f.workspace = workspace
	f.files = files
	return f.targets, f.incomplete, f.err
}

func TestNewQueryRefusesWhatCannotBeAsked(t *testing.T) {
	cases := map[string]struct {
		workspace string
		files     []string
	}{
		"blank workspace": {workspace: "  ", files: []string{"a.go"}},
		"no files":        {workspace: "/ws"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := affectedtargets.NewQuery(tc.workspace, tc.files)

			require.ErrorIs(t, err, affectedtargets.ErrInvalidQuery)
		})
	}
}

func TestNewHandlerRefusesAMissingFinder(t *testing.T) {
	assert.Panics(t, func() { affectedtargets.NewHandler(nil) })
}

func TestExecuteAnswersTheTargetsOfTheFiles(t *testing.T) {
	finder := &fakeFinder{targets: []string{"//pkg:lib"}}
	query, err := affectedtargets.NewQuery("/ws", []string{"/ws/pkg/a.go"})
	require.NoError(t, err)

	result, err := affectedtargets.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"//pkg:lib"}, result.Targets)
	assert.Empty(t, result.Incomplete)
	assert.Equal(t, "/ws", finder.workspace)
	assert.Equal(t, []string{"/ws/pkg/a.go"}, finder.files)
}

func TestExecuteSaysWhyTheAnswerIsPartial(t *testing.T) {
	finder := &fakeFinder{targets: []string{"//pkg:lib"}, incomplete: "no such package 'broken'"}
	query, err := affectedtargets.NewQuery("/ws", []string{"/ws/pkg/a.go"})
	require.NoError(t, err)

	result, err := affectedtargets.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"//pkg:lib"}, result.Targets)
	assert.Equal(t, "no such package 'broken'", result.Incomplete)
}

func TestExecuteSaysWhenNoTargetOwnsTheFiles(t *testing.T) {
	query, err := affectedtargets.NewQuery("/ws", []string{"/ws/README.md"})
	require.NoError(t, err)

	result, err := affectedtargets.NewHandler(&fakeFinder{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Targets)
	assert.Contains(t, result.Incomplete, "no Bazel target")
}

func TestExecuteKeepsTheFinderReasonWhenThereAreNoTargets(t *testing.T) {
	query, err := affectedtargets.NewQuery("/ws", []string{"/ws/a.go"})
	require.NoError(t, err)

	result, err := affectedtargets.NewHandler(&fakeFinder{incomplete: "loading failed"}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "loading failed", result.Incomplete)
}

func TestExecuteSaysWhatItWasDoingWhenTheFinderFails(t *testing.T) {
	cause := errors.New("bazel query: exit 7")
	query, err := affectedtargets.NewQuery("/ws", []string{"/ws/a.go", "/ws/b.go"})
	require.NoError(t, err)

	_, err = affectedtargets.NewHandler(&fakeFinder{err: cause}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "find the targets affected by 2 files")
}

func TestExecuteKeepsTheReasonAndTheCauseWhenTheQueryFailsAltogether(t *testing.T) {
	cause := errors.New("bazel query: exit status 3\nLoading: 0 packages loaded")
	query, err := affectedtargets.NewQuery("/ws", []string{"/ws/a.go"})
	require.NoError(t, err)

	result, err := affectedtargets.NewHandler(&fakeFinder{incomplete: "syntax error in pkg/BUILD", err: cause}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Targets)
	assert.Equal(t, "syntax error in pkg/BUILD", result.Incomplete)
	assert.ErrorIs(t, result.Cause, cause)
}
