package verdict_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func composed(t *testing.T, rulings ...verdict.Ruling) verdict.Result {
	t.Helper()
	result, err := verdict.Compose(rulings, time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	return result
}

func TestAPassingVerdictOfEveryRuleEvaluatedAcceptsWhatTheRunSaw(t *testing.T) {
	result := composed(t, passRuling(t, evidence.SubtypeCodeQuality), passRuling(t, evidence.SubtypeCoverage))

	assert.True(t, result.AcceptsWhatWasSeen())
}

func TestAVerdictWithoutRulingsAcceptsWhatTheRunSaw(t *testing.T) {
	assert.True(t, composed(t).AcceptsWhatWasSeen())
}

func TestAFailingVerdictAcceptsNothing(t *testing.T) {
	result := composed(t, failRuling(t, evidence.SubtypeCodeQuality, "5 errors (max 0)"))

	assert.False(t, result.AcceptsWhatWasSeen())
}

func TestAPassingVerdictWithARuleNobodyEvaluatedAcceptsNothing(t *testing.T) {
	result := composed(t, passRuling(t, evidence.SubtypeCodeQuality), verdict.NotEvaluated(evidence.SubtypeCoverage))

	assert.Equal(t, verdict.OutcomePass, result.Outcome())
	assert.False(t, result.AcceptsWhatWasSeen())
}

func TestAPassingVerdictAcceptsTheFindingsOnlyWhenARuleOfFindingsLookedAtThem(t *testing.T) {
	looked := composed(t, passRuling(t, evidence.SubtypeCodeQuality))
	onlyCoverage := composed(t, passRuling(t, evidence.SubtypeCoverage))
	noRule := composed(t)
	unevaluated := composed(t, verdict.NotEvaluated(evidence.SubtypeCodeQuality))
	failed := composed(t, failRuling(t, evidence.SubtypeCodeQuality, "5 errors (max 0)"))

	assert.True(t, looked.AcceptsFindings())
	assert.False(t, onlyCoverage.AcceptsFindings())
	assert.False(t, noRule.AcceptsFindings())
	assert.False(t, unevaluated.AcceptsFindings())
	assert.False(t, failed.AcceptsFindings())
}

func TestEveryKindOfFindingIsAFindingForWhatAVerdictAccepts(t *testing.T) {
	for _, subtype := range []evidence.Subtype{evidence.SubtypeSAST, evidence.SubtypeSecrets, evidence.SubtypeComplexity, evidence.SubtypeSCA} {
		assert.True(t, composed(t, passRuling(t, subtype)).AcceptsFindings(), subtype.String())
	}
	for _, subtype := range []evidence.Subtype{evidence.SubtypeCoverage, evidence.SubtypeArchitecture, evidence.SubtypeLicense, evidence.SubtypeToolExecution} {
		assert.False(t, composed(t, passRuling(t, subtype)).AcceptsFindings(), subtype.String())
	}
}

func TestAPassingVerdictAcceptsTheViolationsOnlyWhenARuleOfArchitectureLookedAtThem(t *testing.T) {
	looked := composed(t, passRuling(t, evidence.SubtypeArchitecture))
	onlyFindings := composed(t, passRuling(t, evidence.SubtypeCodeQuality))
	noRule := composed(t)
	unevaluated := composed(t, verdict.NotEvaluated(evidence.SubtypeArchitecture))

	assert.True(t, looked.AcceptsViolations())
	assert.False(t, onlyFindings.AcceptsViolations())
	assert.False(t, noRule.AcceptsViolations())
	assert.False(t, unevaluated.AcceptsViolations())
}

func TestAVerdictThatDoesNotAcceptWhatWasSeenAcceptsNeitherFindingsNorViolations(t *testing.T) {
	result := composed(t, passRuling(t, evidence.SubtypeCodeQuality), passRuling(t, evidence.SubtypeArchitecture), verdict.NotEvaluated(evidence.SubtypeTests))

	assert.False(t, result.AcceptsFindings())
	assert.False(t, result.AcceptsViolations())
}

func TestARunStoredAsIncompleteDidNotCompleteItsAnalysis(t *testing.T) {
	stored := composed(t, verdict.ReconstituteRuling(evidence.SubtypeToolExecution, verdict.StateIncomplete, "eslint analysed part"))
	complete := composed(t, passRuling(t, evidence.SubtypeToolExecution))
	withoutComparison := composed(t, passRuling(t, evidence.SubtypeToolExecution), passRuling(t, evidence.SubtypeCoverage).LeftIncomplete("the baseline has no coverage"))

	assert.False(t, stored.AnalysisCompleted())
	assert.True(t, complete.AnalysisCompleted())
	assert.True(t, withoutComparison.AnalysisCompleted())
}
