package gatepolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/domain/project/valueobjects/gatepolicy"
)

func TestNewRuleRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name     string
		subtype  string
		strategy string
		opts     []gatepolicy.RuleOption
	}{
		{name: "blank subtype", subtype: " ", strategy: gatepolicy.StrategyZeroTolerance},
		{name: "blank strategy", subtype: "code_quality", strategy: ""},
		{name: "blank threshold name", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{gatepolicy.WithThreshold(" ", 1)}},
		{name: "negative min resolved", subtype: "code_quality", strategy: gatepolicy.StrategyZeroTolerance,
			opts: []gatepolicy.RuleOption{gatepolicy.WithMinResolved(-1)}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := gatepolicy.NewRule(tcase.subtype, tcase.strategy, tcase.opts...)

			require.Error(t, err)
			assert.ErrorIs(t, err, gatepolicy.ErrInvalidRule)
		})
	}
}

func TestNewRuleExposesConfiguration(t *testing.T) {
	rule, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList,
		gatepolicy.WithForbidden([]string{"GPL-3.0", "AGPL-3.0"}),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90),
		gatepolicy.WithMinResolved(2),
		gatepolicy.WithMinDelta(-1.5),
	)

	require.NoError(t, err)
	assert.Equal(t, "license", rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyForbiddenList, rule.Strategy())
	assert.Equal(t, []string{"GPL-3.0", "AGPL-3.0"}, rule.Forbidden())
	value, ok := rule.Threshold(gatepolicy.ThresholdMin)
	assert.True(t, ok)
	assert.InDelta(t, 90, value, 0)
	_, ok = rule.Threshold(gatepolicy.ThresholdMax)
	assert.False(t, ok)
	assert.Equal(t, map[string]float64{gatepolicy.ThresholdMin: 90}, rule.Thresholds())
	require.NotNil(t, rule.MinResolved())
	assert.Equal(t, 2, *rule.MinResolved())
	require.NotNil(t, rule.MinDelta())
	assert.InDelta(t, -1.5, *rule.MinDelta(), 0)
}

func TestRuleWithoutOptionsHasNoOptionalValues(t *testing.T) {
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)

	require.NoError(t, err)
	assert.Nil(t, rule.MinResolved())
	assert.Nil(t, rule.MinDelta())
	assert.Empty(t, rule.Thresholds())
	assert.Empty(t, rule.Forbidden())
}

func TestRuleAccessorsReturnCopies(t *testing.T) {
	forbidden := []string{"GPL-3.0"}
	rule, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList,
		gatepolicy.WithForbidden(forbidden),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 1),
		gatepolicy.WithMinResolved(1),
		gatepolicy.WithMinDelta(1),
	)
	require.NoError(t, err)

	forbidden[0] = "changed"
	rule.Forbidden()[0] = "changed"
	rule.Thresholds()[gatepolicy.ThresholdMin] = 99
	*rule.MinResolved() = 99
	*rule.MinDelta() = 99

	assert.Equal(t, []string{"GPL-3.0"}, rule.Forbidden())
	assert.Equal(t, map[string]float64{gatepolicy.ThresholdMin: 1}, rule.Thresholds())
	assert.Equal(t, 1, *rule.MinResolved())
	assert.InDelta(t, 1, *rule.MinDelta(), 0)
}

func TestRuleEqual(t *testing.T) {
	build := func(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Rule {
		t.Helper()
		rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
		require.NoError(t, err)
		return rule
	}
	base := build(t, "license", gatepolicy.StrategyForbiddenList,
		gatepolicy.WithForbidden([]string{"A", "B"}), gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(2))

	tests := []struct {
		name     string
		other    gatepolicy.Rule
		expected bool
	}{
		{name: "identical", other: build(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"A", "B"}), gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(2)), expected: true},
		{name: "forbidden in other order", other: build(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"B", "A"}), gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(2)), expected: true},
		{name: "different subtype", other: build(t, "coverage", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"A", "B"}), gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(2))},
		{name: "different strategy", other: build(t, "license", gatepolicy.StrategyMaxViolations,
			gatepolicy.WithForbidden([]string{"A", "B"}), gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(2))},
		{name: "different forbidden", other: build(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"A", "C"}), gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(2))},
		{name: "different threshold", other: build(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"A", "B"}), gatepolicy.WithThreshold("min", 1),
			gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(2))},
		{name: "missing min resolved", other: build(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"A", "B"}), gatepolicy.WithMinDelta(2))},
		{name: "different min delta", other: build(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"A", "B"}), gatepolicy.WithMinResolved(1), gatepolicy.WithMinDelta(3))},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.expected, base.Equal(tcase.other))
		})
	}
}
