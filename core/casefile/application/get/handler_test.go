package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var caseFileID = uuid.NewString()

const projectOne = "33333333-3333-3333-3333-333333333331"

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		wantErr bool
	}{
		{name: "validQuery", id: caseFileID, wantErr: false},
		{name: "emptyID", id: "", wantErr: true},
		{name: "whitespaceID", id: "  ", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", testCase.id)
			if testCase.wantErr {
				assert.Error(t, err)
				assert.ErrorIs(t, err, get.ErrInvalidQuery)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.id, query.ID().String())
		})
	}
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { get.NewHandler(nil, &fakeKeys{}) })
	assert.Panics(t, func() { get.NewHandler(&fakeCaseFileGetter{}, nil) })
}

func TestExecuteReturnsResult(t *testing.T) {
	now := time.Now()
	coverage := 92.3
	expected := &get.CaseFileDetail{
		ID:               "cf-1",
		ProjectID:        projectOne,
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
		Evidences: []get.EvidenceSummary{
			{
				ID:          "ev-1",
				Subtype:     "lint",
				Source:      "pmd",
				CollectedAt: now,
			},
		},
		Rulings: []get.RulingView{
			{
				Subtype: "new_findings",
				Passed:  true,
				Detail:  "0 new findings",
			},
		},
	}
	fake := &fakeCaseFileGetter{result: expected}
	h := get.NewHandler(fake, &fakeKeys{byProject: map[string]string{projectOne: "payments-api"}})

	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", caseFileID)
	require.NoError(t, err)

	result, err := h.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, expected.ID, result.ID)
	assert.Equal(t, expected.ProjectID, result.ProjectID)
	assert.Equal(t, "payments-api", result.ProjectKey)
	assert.Equal(t, expected.VerdictOutcome, result.VerdictOutcome)
	assert.Len(t, result.Evidences, 1)
	assert.Equal(t, "ev-1", result.Evidences[0].ID)
	assert.Len(t, result.Rulings, 1)
	assert.True(t, result.Rulings[0].Passed)
}

func TestExecutePropagatesError(t *testing.T) {
	queryErr := errors.New("not found")
	fake := &fakeCaseFileGetter{err: queryErr}
	h := get.NewHandler(fake, &fakeKeys{byProject: map[string]string{projectOne: "payments-api"}})

	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", caseFileID)
	require.NoError(t, err)

	_, err = h.Execute(context.Background(), query)

	assert.ErrorIs(t, err, queryErr)
}

func TestExecuteFailsWhenTheKeyOfTheProjectCannotBeRead(t *testing.T) {
	cause := errors.New("projects down")
	fake := &fakeCaseFileGetter{result: &get.CaseFileDetail{ID: "cf-1", ProjectID: projectOne}}
	query, err := get.NewQuery("22222222-2222-2222-2222-222222222222", caseFileID)
	require.NoError(t, err)

	_, err = get.NewHandler(fake, &fakeKeys{err: cause}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.ErrorContains(t, err, "project key of the case file")
}

func TestErrInvalidQueryIsClassifiedAsValidation(t *testing.T) {
	_, err := get.NewQuery("22222222-2222-2222-2222-222222222222", "")
	require.Error(t, err)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func counted(count int) *int { return &count }
