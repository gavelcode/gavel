package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/application/get"
)

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		wantErr bool
	}{
		{name: "validQuery", id: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1", wantErr: false},
		{name: "emptyID", id: "", wantErr: true},
		{name: "whitespaceID", id: "  ", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", testCase.id)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.id, query.ID().String())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { get.NewHandler(nil, &fakeVerdicts{}, &fakeKeys{}) })
	assert.Panics(t, func() { get.NewHandler(&fakePleadingGetter{}, nil, &fakeKeys{}) })
	assert.Panics(t, func() { get.NewHandler(&fakePleadingGetter{}, &fakeVerdicts{}, nil) })
}

func TestExecuteReturnsTheDetailWithTheVerdictOfItsProjectAndCommit(t *testing.T) {
	now := time.Now()
	detail := &get.PleadingDetail{
		ID:           "pr-1",
		ProjectID:    projectOne,
		Number:       42,
		Title:        "Fix bug",
		Petitioner:   "dev",
		SourceBranch: "fix/bug",
		TargetBranch: "main",
		CommitSHA:    "abc123",
		RunBranch:    "fix/bug",
		FiledAt:      now,
		AmendedAt:    now,
	}
	gate := &get.GateResult{Passed: true, CaseFileID: "run-1", Conditions: []get.GateCondition{{Subject: "coverage", Name: "coverage", Operator: "at_least", MeasuredText: "80.0%", LimitText: "70.0%", State: "passed"}}}
	verdicts := &fakeVerdicts{result: gate}
	h := get.NewHandler(&fakePleadingGetter{result: detail}, verdicts, &fakeKeys{byProject: map[string]string{projectOne: "alpha"}})

	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "pr-1", result.ID)
	assert.Equal(t, projectOne, result.ProjectID)
	assert.Equal(t, 42, result.Number)
	assert.Equal(t, "Fix bug", result.Title)
	assert.Equal(t, "dev", result.Petitioner)
	assert.Equal(t, gate, result.GateResult)
	assert.Equal(t, projectOne, verdicts.projectID)
	assert.Equal(t, "abc123", verdicts.commitSHA)
	assert.Equal(t, "fix/bug", verdicts.branch, "the verdict is the one of the branch the run was recorded under")
	assert.Equal(t, "alpha", result.ProjectKey)
	assert.Equal(t, "run-1", result.CaseFileID)
}

func TestExecuteLeavesTheGateResultEmptyWhenTheCommitHasNoVerdict(t *testing.T) {
	detail := &get.PleadingDetail{ID: "pr-1", ProjectID: projectOne, CommitSHA: "abc123"}
	h := get.NewHandler(&fakePleadingGetter{result: detail}, &fakeVerdicts{}, &fakeKeys{byProject: map[string]string{projectOne: "alpha"}})
	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Nil(t, result.GateResult)
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("connection failed")
	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1")
	require.NoError(t, err)

	_, err = get.NewHandler(&fakePleadingGetter{err: queryErr}, &fakeVerdicts{}, &fakeKeys{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, queryErr)

	detail := &get.PleadingDetail{ID: "pr-1", ProjectID: projectOne, CommitSHA: "abc123"}
	verdicts := &fakeVerdicts{err: queryErr}
	_, err = get.NewHandler(&fakePleadingGetter{result: detail}, verdicts, &fakeKeys{byProject: map[string]string{projectOne: "alpha"}}).Execute(context.Background(), query)
	require.ErrorIs(t, err, queryErr)
	assert.Contains(t, err.Error(), "verdict")
}

func TestExecuteSaysWhatFailedWhenTheKeyOfTheProjectCannotBeRead(t *testing.T) {
	detail := &get.PleadingDetail{ID: "pr-1", ProjectID: projectOne, CommitSHA: "abc123"}
	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1")
	require.NoError(t, err)
	cause := errors.New("down")

	_, err = get.NewHandler(&fakePleadingGetter{result: detail}, &fakeVerdicts{}, &fakeKeys{err: cause}).Execute(context.Background(), query)
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "key")

	_, err = get.NewHandler(&fakePleadingGetter{result: detail}, &fakeVerdicts{}, &fakeKeys{byProject: map[string]string{}}).Execute(context.Background(), query)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no key")
}

const projectOne = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1"

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "")
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}
