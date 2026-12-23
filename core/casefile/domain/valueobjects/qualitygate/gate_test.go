package qualitygate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
)

func TestNewQualityGateValid(t *testing.T) {
	rules := buildTwoRules(t)
	gate, err := qualitygate.NewGate(rules)
	require.NoError(t, err)
	assert.Len(t, gate.Rules(), 2)
}

func TestNewQualityGateEmptyRulesValid(t *testing.T) {
	gate, err := qualitygate.NewGate(nil)
	require.NoError(t, err)
	assert.Empty(t, gate.Rules())
}

func TestNewQualityGateDuplicateSubtype(t *testing.T) {
	strategy := qualitygate.NewZeroTolerance()
	rule1, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, strategy)
	require.NoError(t, err)

	pctStrategy, err := qualitygate.NewMinPercentage(80)
	require.NoError(t, err)
	rule2, err := qualitygate.NewRule(evidence.SubtypeCoverage, pctStrategy)
	require.NoError(t, err)

	_, err = qualitygate.NewGate([]qualitygate.Rule{rule1, rule1})
	require.Error(t, err)
	assert.ErrorIs(t, err, qualitygate.ErrInvalidGate)

	_, err = qualitygate.NewGate([]qualitygate.Rule{rule1, rule2})
	require.NoError(t, err)
}

func TestQualityGateRulesDefensiveCopy(t *testing.T) {
	rules := buildTwoRules(t)
	gate, err := qualitygate.NewGate(rules)
	require.NoError(t, err)

	returned := gate.Rules()
	returned[0] = qualitygate.Rule{}
	assert.NotEqual(t, returned[0], gate.Rules()[0])
}

func buildTwoRules(t *testing.T) []qualitygate.Rule {
	t.Helper()
	strategy := qualitygate.NewZeroTolerance()
	rule1, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, strategy)
	require.NoError(t, err)

	pctStrategy, err := qualitygate.NewMinPercentage(80)
	require.NoError(t, err)
	rule2, err := qualitygate.NewRule(evidence.SubtypeCoverage, pctStrategy)
	require.NoError(t, err)

	return []qualitygate.Rule{rule1, rule2}
}

func TestDemandingEvidenceReturnsACopyThatDemandsItAndLeavesTheOriginalAlone(t *testing.T) {
	original, err := qualitygate.NewGate(nil)
	require.NoError(t, err)

	demanding := original.DemandingEvidence()

	assert.True(t, demanding.DemandsEvidence())
	assert.False(t, original.DemandsEvidence())
}

func TestDemandingEvidenceKeepsTheRules(t *testing.T) {
	rule, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance())
	require.NoError(t, err)
	original, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)

	demanding := original.DemandingEvidence()

	assert.Equal(t, original.Rules(), demanding.Rules())
}
