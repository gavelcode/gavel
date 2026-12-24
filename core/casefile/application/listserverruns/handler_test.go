package listserverruns_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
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

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, finder.runs, result.Runs)
	assert.Equal(t, "core", finder.project)
	assert.Equal(t, 7, finder.limit)
}

func TestHandler_ReturnsTheFinderError(t *testing.T) {
	failure := errors.New("unreachable")
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(&fakeFinder{err: failure}, &fakeKeys{}).Execute(context.Background(), query)

	require.ErrorIs(t, err, failure)
}

func TestNewHandler_RejectsAMissingFinder(t *testing.T) {
	assert.Panics(t, func() { listserverruns.NewHandler(nil, &fakeKeys{}) })
}

func TestNewHandler_RejectsMissingKeys(t *testing.T) {
	assert.Panics(t, func() { listserverruns.NewHandler(&fakeFinder{}, nil) })
}

func TestHandler_AsksTheServerForTheKeyOfTheProjectThatGavelYamlDeclaresWithThatName(t *testing.T) {
	finder := &fakeFinder{}
	keys := &fakeKeys{keys: map[string]string{"My Project": "my-project"}}
	query, err := listserverruns.NewQuery("My Project", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(finder, keys).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "my-project", finder.project)
}

func TestHandler_AsksTheServerForTheTextAsGivenWhenGavelYamlDeclaresNoProjectWithThatName(t *testing.T) {
	finder := &fakeFinder{}
	query, err := listserverruns.NewQuery("created-in-the-web", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(finder, &fakeKeys{keys: map[string]string{"other": "other"}}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "created-in-the-web", finder.project)
}

func TestHandler_AnUnreadableGavelYamlIsNotAnError(t *testing.T) {
	finder := &fakeFinder{}
	logs := &bytes.Buffer{}
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)
	handler := listserverruns.NewHandler(finder, &fakeKeys{err: errors.New("no gavel.yaml")},
		listserverruns.WithLogger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))

	_, err = handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "core", finder.project)
	assert.Contains(t, logs.String(), "level=DEBUG")
	assert.NotContains(t, logs.String(), "level=WARN")
}
