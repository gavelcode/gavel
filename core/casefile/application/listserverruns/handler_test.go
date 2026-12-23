package listserverruns_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
)

func TestNewQuery_RejectsAnEmptyProject(t *testing.T) {
	_, err := listserverruns.NewQuery("  ", 10)

	require.ErrorIs(t, err, listserverruns.ErrInvalidQuery)
}

func TestNewQuery_KeepsTheProjectAndTheLimit(t *testing.T) {
	query, err := listserverruns.NewQuery("core", 5)

	require.NoError(t, err)
	assert.Equal(t, "core", query.Project())
	assert.Equal(t, 5, query.Limit())
}

func TestHandler_ListsTheRunsInTheOrderTheFinderGivesThem(t *testing.T) {
	coverage := 91.5
	finder := &fakeFinder{runs: []listserverruns.RunView{
		{CommitSHA: "newer", Branch: "main", CoveragePercent: &coverage, TotalFindings: 3, NewFindings: 1, ResolvedFindings: 2, VerdictOutcome: "pass", CreatedAt: time.Unix(20, 0)},
		{CommitSHA: "older", Branch: "feat", VerdictOutcome: "fail", CreatedAt: time.Unix(10, 0)},
	}}
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, finder.runs, result.Runs)
	assert.Equal(t, "core", finder.project)
	assert.Equal(t, 7, finder.limit)
}

func TestHandler_ReturnsTheFinderErrorUnchanged(t *testing.T) {
	failure := errors.New("unreachable")
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(&fakeFinder{err: failure}).Execute(context.Background(), query)

	require.ErrorIs(t, err, failure)
	assert.Equal(t, failure.Error(), err.Error())
}

func TestNewHandler_RejectsAMissingFinder(t *testing.T) {
	assert.Panics(t, func() { listserverruns.NewHandler(nil) })
}
