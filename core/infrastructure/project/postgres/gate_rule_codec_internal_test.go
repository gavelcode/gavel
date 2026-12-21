package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/domain/project/valueobjects/gatepolicy"
)

func TestGateRuleCodecSerializesStablePersistedForm(t *testing.T) {
	tests := []struct {
		name         string
		subtype      string
		strategy     string
		opts         []gatepolicy.RuleOption
		expectedJSON string
	}{
		{name: "zero tolerance", subtype: "code_quality", strategy: gatepolicy.StrategyZeroTolerance,
			expectedJSON: `{}`},
		{name: "count by severity", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: []gatepolicy.RuleOption{
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0),
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 5),
				gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 12),
			},
			expectedJSON: `{"maxError":0,"maxNote":12,"maxWarning":5}`},
		{name: "min percentage", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts:         []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90)},
			expectedJSON: `{"min":90}`},
		{name: "min percentage fractional", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts:         []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 87.5)},
			expectedJSON: `{"min":87.5}`},
		{name: "forbidden list", subtype: "license", strategy: gatepolicy.StrategyForbiddenList,
			opts:         []gatepolicy.RuleOption{gatepolicy.WithForbidden([]string{"GPL-3.0", "AGPL-3.0"})},
			expectedJSON: `{"forbidden":["GPL-3.0","AGPL-3.0"]}`},
		{name: "max violations", subtype: "architecture", strategy: gatepolicy.StrategyMaxViolations,
			opts:         []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 3)},
			expectedJSON: `{"max":3}`},
		{name: "min new code coverage", subtype: "new_code_coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage,
			opts:         []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80)},
			expectedJSON: `{"min":80}`},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			rule, err := gatepolicy.NewRule(tcase.subtype, tcase.strategy, tcase.opts...)
			require.NoError(t, err)

			strategyType, params, err := serializeRule(rule)

			require.NoError(t, err)
			assert.Equal(t, tcase.strategy, strategyType)
			assert.Equal(t, tcase.expectedJSON, params)

			loaded, err := deserializeRule(tcase.subtype, strategyType, params)
			require.NoError(t, err)
			assert.True(t, rule.Equal(loaded))
		})
	}
}

func TestGateRuleCodecLoadsRowsWrittenBeforeThePolicyExisted(t *testing.T) {
	rule, err := deserializeRule("code_quality", "count_by_severity", `{"maxError":1,"maxNote":3,"maxWarning":2}`)

	require.NoError(t, err)
	expected, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 2),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 3))
	require.NoError(t, err)
	assert.True(t, expected.Equal(rule))
}

func TestGateRuleCodecRejectsMalformedParams(t *testing.T) {
	_, err := deserializeRule("coverage", "min_percentage", `not json`)

	require.Error(t, err)
}
