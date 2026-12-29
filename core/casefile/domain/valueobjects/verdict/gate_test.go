package verdict_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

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

func TestTheRulingsThatAreAlwaysThereAreTheToolExecutionAndTheTests(t *testing.T) {
	assert.Equal(t, []evidence.Subtype{evidence.SubtypeToolExecution, evidence.SubtypeTests}, verdict.AlwaysThere())
}

func TestAListOfStoredSubtypesIsJudgedByAGateOnlyWithOneThatComesFromIt(t *testing.T) {
	assert.False(t, verdict.JudgedByGate([]string{"tool_execution", "tests"}))
	assert.False(t, verdict.JudgedByGate(nil))
	assert.True(t, verdict.JudgedByGate([]string{"tool_execution", "code_quality"}))
}

func TestTheNoteOfARunNoGateJudgedNamesTheProjectAndSaysPassSaysNothing(t *testing.T) {
	assert.Equal(t, "No quality gate is set for core: nothing was demanded, so PASS says nothing of its quality.", verdict.NoQualityGateNote("core"))
}
