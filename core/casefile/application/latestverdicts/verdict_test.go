package latestverdicts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
)

func TestAVerdictWithoutOutcomeIsNotJudged(t *testing.T) {
	assert.False(t, latestverdicts.Verdict{}.Judged())
	assert.True(t, latestverdicts.Verdict{Outcome: "pass"}.Judged())
	assert.True(t, latestverdicts.Verdict{Outcome: "fail"}.Judged())
}

func TestAVerdictApprovesOnlyWhenItsOutcomeApproves(t *testing.T) {
	assert.True(t, latestverdicts.Verdict{Outcome: "pass"}.Approves())
	assert.False(t, latestverdicts.Verdict{Outcome: "fail"}.Approves())
	assert.False(t, latestverdicts.Verdict{}.Approves())
	assert.False(t, latestverdicts.Verdict{Outcome: "unknown"}.Approves())
}

func TestAConditionOfAFailedRulingSaysIfItWasMet(t *testing.T) {
	ruling := latestverdicts.Ruling{State: "failed"}

	assert.Equal(t, "passed", ruling.StateOf(latestverdicts.Condition{Passed: true}))
	assert.Equal(t, "failed", ruling.StateOf(latestverdicts.Condition{Passed: false}))
}

func TestAConditionOfARulingThatDidNotFailTakesTheStateOfTheRuling(t *testing.T) {
	for _, state := range []string{"passed", "not_evaluated", "incomplete"} {
		ruling := latestverdicts.Ruling{State: state}

		assert.Equal(t, state, ruling.StateOf(latestverdicts.Condition{Passed: true}), state)
		assert.Equal(t, state, ruling.StateOf(latestverdicts.Condition{Passed: false}), state)
	}
}
