package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/application/get"
	"github.com/usegavel/gavel/core/shared/domain/failure"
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
	assert.Panics(t, func() { get.NewHandler(nil, &fakeVerdicts{}) })
	assert.Panics(t, func() { get.NewHandler(&fakePleadingGetter{}, nil) })
}

func TestExecuteReturnsTheDetailWithTheVerdictOfItsProjectAndCommit(t *testing.T) {
	now := time.Now()
	detail := &get.PleadingDetail{
		ID:           "pr-1",
		ProjectID:    "proj-1",
		Number:       42,
		Title:        "Fix bug",
		Petitioner:   "dev",
		SourceBranch: "fix/bug",
		TargetBranch: "main",
		CommitSHA:    "abc123",
		Status:       "open",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	gate := &get.GateResult{Passed: true, Conditions: []get.GateCondition{{Label: "coverage", Operator: ">=", Value: "80", Threshold: "70", Passed: true}}}
	verdicts := &fakeVerdicts{result: gate}
	h := get.NewHandler(&fakePleadingGetter{result: detail}, verdicts)

	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1")
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "pr-1", result.ID)
	assert.Equal(t, "proj-1", result.ProjectID)
	assert.Equal(t, 42, result.Number)
	assert.Equal(t, "Fix bug", result.Title)
	assert.Equal(t, "dev", result.Petitioner)
	assert.Equal(t, gate, result.GateResult)
	assert.Equal(t, "proj-1", verdicts.projectID)
	assert.Equal(t, "abc123", verdicts.commitSHA)
}

func TestExecuteLeavesTheGateResultEmptyWhenTheCommitHasNoVerdict(t *testing.T) {
	detail := &get.PleadingDetail{ID: "pr-1", ProjectID: "proj-1", CommitSHA: "abc123"}
	h := get.NewHandler(&fakePleadingGetter{result: detail}, &fakeVerdicts{})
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

	_, err = get.NewHandler(&fakePleadingGetter{err: queryErr}, &fakeVerdicts{}).Execute(context.Background(), query)
	require.ErrorIs(t, err, queryErr)

	detail := &get.PleadingDetail{ID: "pr-1", ProjectID: "proj-1", CommitSHA: "abc123"}
	verdicts := &fakeVerdicts{err: queryErr}
	_, err = get.NewHandler(&fakePleadingGetter{result: detail}, verdicts).Execute(context.Background(), query)
	require.ErrorIs(t, err, queryErr)
	assert.Contains(t, err.Error(), "verdict")
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "")
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}
