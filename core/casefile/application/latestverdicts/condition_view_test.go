package latestverdicts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestAConditionIsViewedWithTheFiguresItWasJudgedWith(t *testing.T) {
	viewed := latestverdicts.ConditionOf(verdict.AtLeast("coverage", 81.2, 80, verdict.UnitPercent))

	assert.Equal(t, latestverdicts.Condition{
		Name: "coverage", Operator: "at_least", Measured: 81.2, MeasuredText: "81.2%", Limit: 80, LimitText: "80.0%", Unit: "percent", Passed: true,
	}, viewed)
}

func TestAConditionThatWasNotMetIsViewedAsNotPassed(t *testing.T) {
	viewed := latestverdicts.ConditionOf(verdict.AtMost("errors", 2, 0, verdict.UnitCount))

	assert.False(t, viewed.Passed)
	assert.Equal(t, "at_most", viewed.Operator)
	assert.Equal(t, "count", viewed.Unit)
}
