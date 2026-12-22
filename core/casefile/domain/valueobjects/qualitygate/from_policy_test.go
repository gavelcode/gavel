package qualitygate_test

import (
	"math"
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

func TestFromPolicyRejectsRuleWithoutSubtype(t *testing.T) {
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{{}})
	require.NoError(t, err)

	_, err = qualitygate.FromPolicy(policy)

	require.Error(t, err)
	assert.ErrorIs(t, err, evidence.ErrInvalidSubtype)
}

func TestFromPolicyAcceptsEveryPolicyTheProjectAccepts(t *testing.T) {
	subjects := []string{
		"code_quality", "complexity", "sast", "secrets", "malware", "dast", "sca",
		"license", "coverage", "new_code_coverage", "architecture", "tool_execution", "tests",
	}
	strategies := []string{
		gatepolicy.StrategyZeroTolerance, gatepolicy.StrategyCountBySeverity, gatepolicy.StrategyMinPercentage,
		gatepolicy.StrategyForbiddenList, gatepolicy.StrategyMaxViolations, gatepolicy.StrategyMinNewCodeCoverage,
	}
	variants := map[string][]gatepolicy.RuleOption{
		"no options":        nil,
		"maxError zero":     {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0)},
		"maxError max":      {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, math.MaxInt32)},
		"maxWarning zero":   {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 0)},
		"maxWarning max":    {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, math.MaxInt32)},
		"maxNote zero":      {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 0)},
		"maxNote max":       {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, math.MaxInt32)},
		"all severities":    {gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1), gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 2), gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 3)},
		"min zero":          {gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 0)},
		"min hundred":       {gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 100)},
		"max zero":          {gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 0)},
		"max large":         {gatepolicy.WithThreshold(gatepolicy.ThresholdMax, math.MaxInt32)},
		"forbidden one":     {gatepolicy.WithForbidden([]string{"GPL-3.0"})},
		"minResolved zero":  {gatepolicy.WithMinResolved(0)},
		"minDelta negative": {gatepolicy.WithMinDelta(-1.5)},
	}

	accepted := 0
	for _, subject := range subjects {
		for _, strategy := range strategies {
			for name, opts := range variants {
				rule, err := gatepolicy.NewRule(subject, strategy, opts...)
				if err != nil {
					continue
				}
				policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
				if err != nil {
					continue
				}
				accepted++

				_, err = qualitygate.FromPolicy(policy)

				require.NoError(t, err, "subject=%s strategy=%s variant=%s", subject, strategy, name)
			}
		}
	}
	assert.Positive(t, accepted)
}
