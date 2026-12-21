package qualitygate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func policyOf(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return policy
}

func TestFromPolicyBuildsStrategyPerRule(t *testing.T) {
	forbidden, err := qualitygate.NewForbiddenList([]string{"GPL-3.0"})
	require.NoError(t, err)
	countBySeverity, err := qualitygate.NewCountBySeverity(1, 2, 3)
	require.NoError(t, err)
	minPercentage, err := qualitygate.NewMinPercentage(90)
	require.NoError(t, err)
	maxViolations, err := qualitygate.NewMaxViolations(4)
	require.NoError(t, err)
	minNewCode, err := qualitygate.NewMinNewCodeCoverage(75.5)
	require.NoError(t, err)

	tests := []struct {
		name     string
		policy   gatepolicy.Policy
		subtype  evidence.Subtype
		expected qualitygate.Strategy
	}{
		{name: "zero tolerance", subtype: evidence.SubtypeCodeQuality, expected: qualitygate.NewZeroTolerance(),
			policy: policyOf(t, "code_quality", gatepolicy.StrategyZeroTolerance)},
		{name: "count by severity", subtype: evidence.SubtypeCodeQuality, expected: countBySeverity,
			policy: policyOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1),
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 2),
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 3))},
		{name: "min percentage", subtype: evidence.SubtypeCoverage, expected: minPercentage,
			policy: policyOf(t, "coverage", gatepolicy.StrategyMinPercentage,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90))},
		{name: "forbidden list", subtype: evidence.SubtypeLicense, expected: forbidden,
			policy: policyOf(t, "license", gatepolicy.StrategyForbiddenList,
				gatepolicy.WithForbidden([]string{"GPL-3.0"}))},
		{name: "max violations", subtype: evidence.SubtypeArchitecture, expected: maxViolations,
			policy: policyOf(t, "architecture", gatepolicy.StrategyMaxViolations,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 4))},
		{name: "min new code coverage", subtype: evidence.SubtypeNewCodeCoverage, expected: minNewCode,
			policy: policyOf(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 75.5))},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			gate, err := qualitygate.FromPolicy(tcase.policy)

			require.NoError(t, err)
			rule, ok := gate.RuleForSubtype(tcase.subtype)
			require.True(t, ok)
			assert.True(t, tcase.expected.Equal(rule.Strategy()))
		})
	}
}

func TestFromPolicyEmptyPolicyYieldsEmptyGate(t *testing.T) {
	gate, err := qualitygate.FromPolicy(gatepolicy.Policy{})

	require.NoError(t, err)
	assert.Empty(t, gate.Rules())
}

func TestFromPolicyAppliesRuleOptions(t *testing.T) {
	policy := policyOf(t, "coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80),
		gatepolicy.WithMinResolved(3),
		gatepolicy.WithMinDelta(-0.5))

	gate, err := qualitygate.FromPolicy(policy)

	require.NoError(t, err)
	rule, ok := gate.RuleForSubtype(evidence.SubtypeCoverage)
	require.True(t, ok)
	require.NotNil(t, rule.MinResolved())
	assert.Equal(t, 3, *rule.MinResolved())
	require.NotNil(t, rule.MinDelta())
	assert.InDelta(t, -0.5, *rule.MinDelta(), 0)
}

func TestFromPolicyCountBySeverityTreatsAbsentThresholdsAsZero(t *testing.T) {
	policy := policyOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 5))
	expected, err := qualitygate.NewCountBySeverity(0, 5, 0)
	require.NoError(t, err)

	gate, err := qualitygate.FromPolicy(policy)

	require.NoError(t, err)
	rule, _ := gate.RuleForSubtype(evidence.SubtypeCodeQuality)
	assert.True(t, expected.Equal(rule.Strategy()))
}

func TestFromPolicyRejectsInvalidPolicies(t *testing.T) {
	tests := []struct {
		name   string
		policy gatepolicy.Policy
		target error
	}{
		{name: "unknown strategy", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "code_quality", "mystery")},
		{name: "unknown subtype", target: evidence.ErrInvalidSubtype,
			policy: policyOf(t, "mystery", gatepolicy.StrategyZeroTolerance)},
		{name: "missing min", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "coverage", gatepolicy.StrategyMinPercentage)},
		{name: "missing max", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "architecture", gatepolicy.StrategyMaxViolations)},
		{name: "missing new code min", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage)},
		{name: "empty forbidden list", target: qualitygate.ErrInvalidStrategy,
			policy: policyOf(t, "license", gatepolicy.StrategyForbiddenList)},
		{name: "fractional max", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "architecture", gatepolicy.StrategyMaxViolations,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 1.5))},
		{name: "fractional severity threshold", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0.5))},
		{name: "negative severity threshold", target: qualitygate.ErrInvalidStrategy,
			policy: policyOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, -1))},
		{name: "percentage out of range", target: qualitygate.ErrInvalidStrategy,
			policy: policyOf(t, "coverage", gatepolicy.StrategyMinPercentage,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 101))},
		{name: "strategy incompatible with subtype", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "license", gatepolicy.StrategyZeroTolerance)},
		{name: "percentage on wrong subtype", target: qualitygate.ErrInvalidRule,
			policy: policyOf(t, "code_quality", gatepolicy.StrategyMinPercentage,
				gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 50))},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := qualitygate.FromPolicy(tcase.policy)

			require.Error(t, err)
			assert.ErrorIs(t, err, tcase.target)
		})
	}
}
