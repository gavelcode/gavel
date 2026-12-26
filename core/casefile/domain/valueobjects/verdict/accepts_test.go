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

func TestAPassingVerdictOfADegradedAnalysisStillAcceptsWhatTheRunSaw(t *testing.T) {
	result := composed(t, passRuling(t, evidence.SubtypeCodeQuality), verdict.Incomplete(evidence.SubtypeToolExecution, "eslint analysed part"))

	assert.True(t, result.AcceptsWhatWasSeen())
}
