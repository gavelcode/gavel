package verdict_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestAVerdictOfOnlyTheRulingsThatAreAlwaysThereWasNotJudgedByAGate(t *testing.T) {
	result := composed(t, passRuling(t, evidence.SubtypeToolExecution), passRuling(t, evidence.SubtypeTests))

	assert.False(t, result.JudgedByGate())
}

func TestAVerdictWithoutRulingsWasNotJudgedByAGate(t *testing.T) {
	assert.False(t, composed(t).JudgedByGate())
}

func TestAVerdictWithARulingOfTheGateWasJudgedByAGate(t *testing.T) {
	result := composed(t, passRuling(t, evidence.SubtypeToolExecution), verdict.NotEvaluated(evidence.SubtypeCoverage))

	assert.True(t, result.JudgedByGate())
}

func TestWhatAVerdictRestsOnIncludesTheGateOnlyWithASubtypeThatIsNotAlwaysThere(t *testing.T) {
	for name, subtypes := range map[string][]string{
		"always there only": {"tool_execution", "tests"},
		"nothing":           nil,
	} {
		basis, err := verdict.NewBasis(subtypes)
		require.NoError(t, err, name)
		assert.False(t, basis.IncludesGate(), name)
	}
	basis, err := verdict.NewBasis([]string{"tool_execution", "code_quality"})
	require.NoError(t, err)
	assert.True(t, basis.IncludesGate())
}

func TestWhatAVerdictRestsOnRefusesASubtypeThatDoesNotExist(t *testing.T) {
	_, err := verdict.NewBasis([]string{"tests", "vibes"})

	assert.ErrorIs(t, err, evidence.ErrInvalidSubtype)
}

func TestTheNoteOfARunNoGateJudgedNamesTheProjectAndSaysPassSaysNothing(t *testing.T) {
	assert.Equal(t, "No quality gate is set for core: nothing was demanded, so PASS says nothing of its quality.", verdict.NoQualityGateNote("core"))
}
