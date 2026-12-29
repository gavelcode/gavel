package gatepolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func mustRule(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Rule {
	t.Helper()
	rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
	require.NoError(t, err)
	return rule
}

func TestNewPolicyRejectsDuplicateSubtypes(t *testing.T) {
	first := mustRule(t, "code_quality", gatepolicy.StrategyZeroTolerance)
	second := mustRule(t, "code_quality", gatepolicy.StrategyCountBySeverity, severityLimits(0, 0, 0)...)

	_, err := gatepolicy.NewPolicy([]gatepolicy.Rule{first, second})

	require.Error(t, err)
	assert.ErrorIs(t, err, gatepolicy.ErrInvalidPolicy)
}

func TestZeroPolicyIsEmpty(t *testing.T) {
	assert.Empty(t, gatepolicy.Policy{}.Rules())
}

func TestPolicyRulesReturnsCopy(t *testing.T) {
	rule := mustRule(t, "code_quality", gatepolicy.StrategyZeroTolerance)
	input := []gatepolicy.Rule{rule}
	policy, err := gatepolicy.NewPolicy(input)
	require.NoError(t, err)

	input[0] = mustRule(t, "coverage", gatepolicy.StrategyMinPercentage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 50))
	policy.Rules()[0] = mustRule(t, "coverage", gatepolicy.StrategyMinPercentage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 50))

	assert.Equal(t, "code_quality", policy.Rules()[0].Subtype())
}

func TestPolicyEqualIsOrderInsensitive(t *testing.T) {
	quality := mustRule(t, "code_quality", gatepolicy.StrategyZeroTolerance)
	coverage := mustRule(t, "coverage", gatepolicy.StrategyMinPercentage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90))
	otherCoverage := mustRule(t, "coverage", gatepolicy.StrategyMinPercentage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80))

	build := func(rules ...gatepolicy.Rule) gatepolicy.Policy {
		policy, err := gatepolicy.NewPolicy(rules)
		require.NoError(t, err)
		return policy
	}

	tests := []struct {
		name     string
		left     gatepolicy.Policy
		right    gatepolicy.Policy
		expected bool
	}{
		{name: "same order", left: build(quality, coverage), right: build(quality, coverage), expected: true},
		{name: "different order", left: build(quality, coverage), right: build(coverage, quality), expected: true},
		{name: "empty and zero", left: build(), right: gatepolicy.Policy{}, expected: true},
		{name: "different length", left: build(quality), right: build(quality, coverage)},
		{name: "different rule", left: build(quality, coverage), right: build(quality, otherCoverage)},
		{name: "different subtype", left: build(quality), right: build(coverage)},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.expected, tcase.left.Equal(tcase.right))
		})
	}
}

func TestNewPolicyRejectsRuleWithoutSubjectOrStrategy(t *testing.T) {
	_, err := gatepolicy.NewPolicy([]gatepolicy.Rule{{}})

	require.Error(t, err)
	assert.ErrorIs(t, err, gatepolicy.ErrInvalidPolicy)
}

func TestAGateIsDecidedWhenItWasStoredAsDecidedOrHasRules(t *testing.T) {
	withRules, err := gatepolicy.NewPolicy([]gatepolicy.Rule{mustRule(t, "code_quality", gatepolicy.StrategyZeroTolerance)})
	require.NoError(t, err)

	assert.False(t, gatepolicy.Policy{}.GateDecided(false))
	assert.True(t, gatepolicy.Policy{}.GateDecided(true))
	assert.True(t, withRules.GateDecided(false))
}
