package verdict_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestARulingAnswersItsState(t *testing.T) {
	tests := []struct {
		name   string
		ruling verdict.Ruling
		want   string
		passed bool
	}{
		{"passing", verdict.NewRuling(evidence.SubtypeCoverage, true, "ok"), "passed", true},
		{"failing", verdict.NewRuling(evidence.SubtypeCoverage, false, "low"), "failed", false},
		{"not evaluated", verdict.NotEvaluated(evidence.SubtypeCoverage), "not_evaluated", true},
		{"incomplete", verdict.ReconstituteRuling(evidence.SubtypeToolExecution, verdict.StateIncomplete, "semgrep: partial"), "incomplete", true},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.ruling.State().String())
			assert.Equal(t, tcase.passed, tcase.ruling.Passed())
		})
	}
}

func TestAnIncompleteRulingKeepsItsDetailAndIsEvaluated(t *testing.T) {
	ruling := verdict.ReconstituteRuling(evidence.SubtypeToolExecution, verdict.StateIncomplete, "semgrep: partial")

	assert.Equal(t, "semgrep: partial", ruling.Detail())
	assert.True(t, ruling.Evaluated())
}

func TestNewStateAcceptsOnlyTheFourStates(t *testing.T) {
	for _, text := range []string{"passed", "failed", "not_evaluated", "incomplete"} {
		state, err := verdict.NewState(text)
		require.NoError(t, err)
		assert.Equal(t, text, state.String())
	}
	_, err := verdict.NewState("maybe")
	require.ErrorIs(t, err, verdict.ErrInvalidVerdict)
}

func TestReconstituteRulingRestoresWhatWasStored(t *testing.T) {
	for _, text := range []string{"passed", "failed", "not_evaluated", "incomplete"} {
		state, err := verdict.NewState(text)
		require.NoError(t, err)

		ruling := verdict.ReconstituteRuling(evidence.SubtypeSAST, state, "detail")

		assert.Equal(t, text, ruling.State().String())
		assert.Equal(t, "detail", ruling.Detail())
		assert.Equal(t, text != "failed", ruling.Passed())
		assert.Equal(t, text != "not_evaluated", ruling.Evaluated())
	}
}

func TestTheStateOfAConditionThatWasMeasuredAndMetIsPassedWhateverTheStateOfItsRuling(t *testing.T) {
	assert.Equal(t, verdict.StatePassed, verdict.StateFailed.ForCondition(true))
	assert.Equal(t, verdict.StatePassed, verdict.StateIncomplete.ForCondition(true))
	assert.Equal(t, verdict.StatePassed, verdict.StatePassed.ForCondition(true))
}

func TestTheStateOfAConditionThatWasNotMetIsTheFailureOfItsRuling(t *testing.T) {
	assert.Equal(t, verdict.StateFailed, verdict.StateFailed.ForCondition(false))
	assert.Equal(t, verdict.StateIncomplete, verdict.StateIncomplete.ForCondition(false))
}

func TestTheStateOfAConditionOfARulingThatWasNotEvaluatedIsThatOfTheRuling(t *testing.T) {
	assert.Equal(t, verdict.StateNotEvaluated, verdict.StateNotEvaluated.ForCondition(true))
	assert.Equal(t, verdict.StateNotEvaluated, verdict.StateNotEvaluated.ForCondition(false))
}
