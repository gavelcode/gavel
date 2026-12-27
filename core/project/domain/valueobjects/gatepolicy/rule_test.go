package gatepolicy_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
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
		{name: "min resolved above what the server holds", subtype: "code_quality", strategy: gatepolicy.StrategyZeroTolerance,
			opts: []gatepolicy.RuleOption{gatepolicy.WithMinResolved(math.MaxInt32 + 1)}},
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
	rule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90),
		gatepolicy.WithMinDelta(-1.5),
	)

	require.NoError(t, err)
	assert.Equal(t, "coverage", rule.Subtype())
	assert.Equal(t, gatepolicy.StrategyMinPercentage, rule.Strategy())
	assert.Equal(t, map[string]float64{gatepolicy.ThresholdMin: 90}, rule.Thresholds())
	require.NotNil(t, rule.MinDelta())
	assert.InDelta(t, -1.5, *rule.MinDelta(), 0)
	assert.Nil(t, rule.MinResolved())

	licenses, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList,
		gatepolicy.WithForbidden([]string{"GPL-3.0", "AGPL-3.0"}))
	require.NoError(t, err)
	assert.Equal(t, []string{"GPL-3.0", "AGPL-3.0"}, licenses.Forbidden())

	findings, err := gatepolicy.NewRule("sast", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(2))
	require.NoError(t, err)
	require.NotNil(t, findings.MinResolved())
	assert.Equal(t, 2, *findings.MinResolved())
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
	licenses, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList, gatepolicy.WithForbidden(forbidden))
	require.NoError(t, err)
	coverage, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 1), gatepolicy.WithMinDelta(1))
	require.NoError(t, err)
	findings, err := gatepolicy.NewRule("sast", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(1))
	require.NoError(t, err)

	forbidden[0] = "changed"
	licenses.Forbidden()[0] = "changed"
	coverage.Thresholds()[gatepolicy.ThresholdMin] = 99
	*coverage.MinDelta() = 99
	*findings.MinResolved() = 99

	assert.Equal(t, []string{"GPL-3.0"}, licenses.Forbidden())
	assert.Equal(t, map[string]float64{gatepolicy.ThresholdMin: 1}, coverage.Thresholds())
	assert.InDelta(t, 1, *coverage.MinDelta(), 0)
	assert.Equal(t, 1, *findings.MinResolved())
}

func TestRuleEqual(t *testing.T) {
	build := func(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Rule {
		t.Helper()
		rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
		require.NoError(t, err)
		return rule
	}
	coverage := func(t *testing.T, min float64, delta float64) gatepolicy.Rule {
		t.Helper()
		return build(t, "coverage", gatepolicy.StrategyMinPercentage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, min), gatepolicy.WithMinDelta(delta))
	}
	licenses := func(t *testing.T, values ...string) gatepolicy.Rule {
		t.Helper()
		return build(t, "license", gatepolicy.StrategyForbiddenList, gatepolicy.WithForbidden(values))
	}
	findings := func(t *testing.T, subtype string, resolved int) gatepolicy.Rule {
		t.Helper()
		return build(t, subtype, gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(resolved))
	}

	tests := []struct {
		name     string
		left     gatepolicy.Rule
		right    gatepolicy.Rule
		expected bool
	}{
		{name: "identical", left: coverage(t, 80, 2), right: coverage(t, 80, 2), expected: true},
		{name: "forbidden in other order", left: licenses(t, "A", "B"), right: licenses(t, "B", "A"), expected: true},
		{name: "different subtype", left: findings(t, "sast", 1), right: findings(t, "secrets", 1)},
		{name: "different strategy", left: build(t, "sast", gatepolicy.StrategyZeroTolerance),
			right: build(t, "sast", gatepolicy.StrategyCountBySeverity, severityLimits(0, 0, 0)...)},
		{name: "different forbidden", left: licenses(t, "A", "B"), right: licenses(t, "A", "C")},
		{name: "different threshold", left: coverage(t, 80, 2), right: coverage(t, 81, 2)},
		{name: "missing min resolved", left: findings(t, "sast", 1), right: build(t, "sast", gatepolicy.StrategyZeroTolerance)},
		{name: "different min resolved", left: findings(t, "sast", 1), right: findings(t, "sast", 2)},
		{name: "different min delta", left: coverage(t, 80, 2), right: coverage(t, 80, 3)},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.expected, tcase.left.Equal(tcase.right))
		})
	}
}

func TestWithForbiddenTrimsDropsBlanksAndRepeatsKeepingTheOrder(t *testing.T) {
	rule, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList,
		gatepolicy.WithForbidden([]string{" GPL-3.0 ", "", "AGPL-3.0", "GPL-3.0", "  "}))

	require.NoError(t, err)
	assert.Equal(t, []string{"GPL-3.0", "AGPL-3.0"}, rule.Forbidden())
}

func TestRuleEqualDetectsARepeatedForbiddenValueAsAChange(t *testing.T) {
	build := func(values ...string) gatepolicy.Rule {
		rule, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList, gatepolicy.WithForbidden(values))
		require.NoError(t, err)
		return rule
	}

	assert.False(t, build("GPL", "AGPL").Equal(build("GPL", "GPL")))
	assert.True(t, build("GPL", "AGPL").Equal(build("AGPL", "GPL")))
}
