package verdict_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestAtLeastPassesWhenTheMeasuredValueReachesTheLimit(t *testing.T) {
	assert.True(t, verdict.AtLeast("coverage", 90, 90, verdict.UnitPercent).Passed())
	assert.True(t, verdict.AtLeast("coverage", 91, 90, verdict.UnitPercent).Passed())
	assert.False(t, verdict.AtLeast("coverage", 88, 90, verdict.UnitPercent).Passed())
}

func TestAtMostPassesWhenTheMeasuredValueStaysWithinTheLimit(t *testing.T) {
	assert.True(t, verdict.AtMost("errors", 0, 0, verdict.UnitCount).Passed())
	assert.True(t, verdict.AtMost("errors", 2, 3, verdict.UnitCount).Passed())
	assert.False(t, verdict.AtMost("errors", 4, 3, verdict.UnitCount).Passed())
}

func TestAConditionSaysWhatWasMeasured(t *testing.T) {
	condition := verdict.AtLeast("coverage change", -1, 0, verdict.UnitPercent)

	assert.Equal(t, "coverage change", condition.Name())
	assert.Equal(t, verdict.OperatorAtLeast, condition.Operator())
	assert.InDelta(t, -1.0, condition.Measured(), 0)
	assert.InDelta(t, 0.0, condition.Limit(), 0)
	assert.Equal(t, verdict.UnitPercent, condition.Unit())
}

func TestReconstituteConditionReturnsTheSameCondition(t *testing.T) {
	original := verdict.AtMost("warnings", 5, 3, verdict.UnitCount)

	restored, err := verdict.ReconstituteCondition(original.Name(), original.Operator().String(), original.Measured(), original.Limit(), original.Unit().String())

	require.NoError(t, err)
	assert.Equal(t, original, restored)
}

func TestReconstituteConditionRejectsWhatItCannotRead(t *testing.T) {
	tests := []struct {
		name     string
		cname    string
		operator string
		unit     string
	}{
		{"blank name", " ", "at_least", "percent"},
		{"unknown operator", "coverage", "equal", "percent"},
		{"unknown unit", "coverage", "at_least", "bytes"},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := verdict.ReconstituteCondition(tcase.cname, tcase.operator, 1, 2, tcase.unit)

			require.ErrorIs(t, err, verdict.ErrInvalidVerdict)
		})
	}
}

func TestARulingKeepsItsConditionsAndCopiesThem(t *testing.T) {
	conditions := []verdict.Condition{verdict.AtLeast("coverage", 88, 90, verdict.UnitPercent)}

	ruling := verdict.NewRuling(evidence.SubtypeCoverage, false, "88.0% coverage (min 90.0%)", conditions...)
	conditions[0] = verdict.AtLeast("other", 1, 1, verdict.UnitCount)
	returned := ruling.Conditions()
	returned[0] = verdict.AtLeast("other", 1, 1, verdict.UnitCount)

	require.Len(t, ruling.Conditions(), 1)
	assert.Equal(t, "coverage", ruling.Conditions()[0].Name())
}

func TestARulingWithoutNumbersHasNoConditions(t *testing.T) {
	assert.Empty(t, verdict.NewRuling(evidence.SubtypeTests, false, "tests failed").Conditions())
}
