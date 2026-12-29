package gatepolicy_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func threshold(name string, value float64) gatepolicy.RuleOption {
	return gatepolicy.WithThreshold(name, value)
}

func severityLimits(maxError, maxWarning, maxNote float64) []gatepolicy.RuleOption {
	return []gatepolicy.RuleOption{
		threshold(gatepolicy.ThresholdMaxError, maxError),
		threshold(gatepolicy.ThresholdMaxWarning, maxWarning),
		threshold(gatepolicy.ThresholdMaxNote, maxNote),
	}
}

func TestNewRuleValidatesConfiguration(t *testing.T) {
	tests := []struct {
		name     string
		subtype  string
		strategy string
		opts     []gatepolicy.RuleOption
		valid    bool
	}{
		{name: "unknown subject", subtype: "bogus", strategy: gatepolicy.StrategyZeroTolerance},
		{name: "unknown strategy", subtype: "code_quality", strategy: "bogus"},
		{name: "zero tolerance on finding subject", subtype: "sast", strategy: gatepolicy.StrategyZeroTolerance, valid: true},
		{name: "zero tolerance on coverage", subtype: "coverage", strategy: gatepolicy.StrategyZeroTolerance},
		{name: "count by severity without thresholds", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity},
		{name: "count by severity without max error", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMaxWarning, 0), threshold(gatepolicy.ThresholdMaxNote, 0)}},
		{name: "count by severity without max warning", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMaxError, 0), threshold(gatepolicy.ThresholdMaxNote, 0)}},
		{name: "count by severity without max note", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMaxError, 0), threshold(gatepolicy.ThresholdMaxWarning, 0)}},
		{name: "count by severity on license", subtype: "license", strategy: gatepolicy.StrategyCountBySeverity},
		{name: "count fractional", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: severityLimits(1.5, 0, 0)},
		{name: "count negative", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: severityLimits(0, -1, 0)},
		{name: "count too large", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: severityLimits(0, 0, math.MaxInt32+1)},
		{name: "count nan", subtype: "code_quality", strategy: gatepolicy.StrategyCountBySeverity,
			opts: severityLimits(0, 0, math.NaN())},
		{name: "count with whole thresholds", subtype: "complexity", strategy: gatepolicy.StrategyCountBySeverity,
			opts: severityLimits(0, 2, 4), valid: true},
		{name: "min percentage without min", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage},
		{name: "min percentage on code quality", subtype: "code_quality", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50)}},
		{name: "min percentage below range", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, -0.1)}},
		{name: "min percentage above range", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 100.1)}},
		{name: "min percentage at bounds", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 100)}, valid: true},
		{name: "forbidden list empty", subtype: "license", strategy: gatepolicy.StrategyForbiddenList},
		{name: "forbidden list on sca", subtype: "sca", strategy: gatepolicy.StrategyForbiddenList,
			opts: []gatepolicy.RuleOption{gatepolicy.WithForbidden([]string{"GPL-3.0"})}},
		{name: "forbidden list ok", subtype: "license", strategy: gatepolicy.StrategyForbiddenList,
			opts: []gatepolicy.RuleOption{gatepolicy.WithForbidden([]string{"GPL-3.0"})}, valid: true},
		{name: "max violations without max", subtype: "architecture", strategy: gatepolicy.StrategyMaxViolations},
		{name: "max violations fractional", subtype: "architecture", strategy: gatepolicy.StrategyMaxViolations,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMax, 0.5)}},
		{name: "max violations negative", subtype: "architecture", strategy: gatepolicy.StrategyMaxViolations,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMax, -1)}},
		{name: "max violations on coverage", subtype: "coverage", strategy: gatepolicy.StrategyMaxViolations,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMax, 1)}},
		{name: "max violations ok", subtype: "architecture", strategy: gatepolicy.StrategyMaxViolations,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMax, 3)}, valid: true},
		{name: "new code coverage without min", subtype: "new_code_coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage},
		{name: "new code coverage on coverage", subtype: "coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50)}},
		{name: "new code coverage out of range", subtype: "new_code_coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 101)}},
		{name: "new code coverage ok", subtype: "new_code_coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 80)}, valid: true},
		{name: "min resolved on finding subject", subtype: "sast", strategy: gatepolicy.StrategyZeroTolerance,
			opts: []gatepolicy.RuleOption{gatepolicy.WithMinResolved(5)}, valid: true},
		{name: "min resolved on architecture", subtype: "architecture", strategy: gatepolicy.StrategyMaxViolations,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMax, 3), gatepolicy.WithMinResolved(1)}, valid: true},
		{name: "min resolved on coverage", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinResolved(5)}},
		{name: "min resolved on license", subtype: "license", strategy: gatepolicy.StrategyForbiddenList,
			opts: []gatepolicy.RuleOption{gatepolicy.WithForbidden([]string{"GPL-3.0"}), gatepolicy.WithMinResolved(5)}},
		{name: "min resolved on new code coverage", subtype: "new_code_coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinResolved(5)}},
		{name: "min delta on coverage", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinDelta(-1.5)}, valid: true},
		{name: "min delta on code quality", subtype: "code_quality", strategy: gatepolicy.StrategyZeroTolerance,
			opts: []gatepolicy.RuleOption{gatepolicy.WithMinDelta(0)}},
		{name: "min delta on new code coverage", subtype: "new_code_coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinDelta(0)}},
		{name: "min delta nan", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinDelta(math.NaN())}},
		{name: "min delta positive infinity", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinDelta(math.Inf(1))}},
		{name: "min delta negative infinity", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinDelta(math.Inf(-1))}},
		{name: "forbidden list of blanks", subtype: "license", strategy: gatepolicy.StrategyForbiddenList,
			opts: []gatepolicy.RuleOption{gatepolicy.WithForbidden([]string{" ", ""})}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := gatepolicy.NewRule(tcase.subtype, tcase.strategy, tcase.opts...)

			if tcase.valid {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.ErrorIs(t, err, gatepolicy.ErrInvalidRule)
		})
	}
}

func TestEverySubjectAndStrategyCombinationHasAnAcceptanceAnswer(t *testing.T) {
	subjects := []string{
		"code_quality", "complexity", "sast", "secrets", "malware", "dast", "sca",
		"license", "coverage", "new_code_coverage", "architecture", "tool_execution", "tests",
	}
	strategies := []struct {
		name string
		opts []gatepolicy.RuleOption
	}{
		{name: gatepolicy.StrategyZeroTolerance},
		{name: gatepolicy.StrategyCountBySeverity, opts: severityLimits(0, 0, 0)},
		{name: gatepolicy.StrategyMinPercentage, opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50)}},
		{name: gatepolicy.StrategyForbiddenList, opts: []gatepolicy.RuleOption{gatepolicy.WithForbidden([]string{"GPL-3.0"})}},
		{name: gatepolicy.StrategyMaxViolations, opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMax, 1)}},
		{name: gatepolicy.StrategyMinNewCodeCoverage, opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50)}},
	}

	accepted := 0
	for _, subject := range subjects {
		for _, strategy := range strategies {
			if _, err := gatepolicy.NewRule(subject, strategy.name, strategy.opts...); err == nil {
				accepted++
			}
		}
	}

	assert.Equal(t, 7*2+1+1+1+1, accepted)
}

func TestNewRuleNamesTheConditionAndTheSubjectItRefuses(t *testing.T) {
	_, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		threshold(gatepolicy.ThresholdMin, 50), gatepolicy.WithMinResolved(5))

	require.ErrorIs(t, err, gatepolicy.ErrInvalidRule)
	assert.Contains(t, err.Error(), "min_resolved")
	assert.Contains(t, err.Error(), "coverage")

	_, err = gatepolicy.NewRule("sast", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinDelta(0))

	require.ErrorIs(t, err, gatepolicy.ErrInvalidRule)
	assert.Contains(t, err.Error(), "min_delta")
	assert.Contains(t, err.Error(), "sast")
}

func TestNewRuleRefusesAParameterItsStrategyDoesNotUse(t *testing.T) {
	forbidden := gatepolicy.WithForbidden([]string{"GPL-3.0"})
	tests := []struct {
		name     string
		subtype  string
		strategy string
		opts     []gatepolicy.RuleOption
		named    string
	}{
		{name: "threshold on zero tolerance", subtype: "sast", strategy: gatepolicy.StrategyZeroTolerance,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50)}, named: `"min"`},
		{name: "unknown threshold on count by severity", subtype: "sast", strategy: gatepolicy.StrategyCountBySeverity,
			opts: append(severityLimits(0, 0, 0), threshold("max_error", 0)), named: `"max_error"`},
		{name: "max on min percentage", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), threshold(gatepolicy.ThresholdMax, 90)}, named: `"max"`},
		{name: "max on min new code coverage", subtype: "new_code_coverage", strategy: gatepolicy.StrategyMinNewCodeCoverage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), threshold(gatepolicy.ThresholdMax, 90)}, named: `"max"`},
		{name: "min on max violations", subtype: "architecture", strategy: gatepolicy.StrategyMaxViolations,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMax, 1), threshold(gatepolicy.ThresholdMin, 0)}, named: `"min"`},
		{name: "threshold on forbidden list", subtype: "license", strategy: gatepolicy.StrategyForbiddenList,
			opts: []gatepolicy.RuleOption{forbidden, threshold(gatepolicy.ThresholdMax, 1)}, named: `"max"`},
		{name: "forbidden list on zero tolerance", subtype: "sast", strategy: gatepolicy.StrategyZeroTolerance,
			opts: []gatepolicy.RuleOption{forbidden}, named: "forbidden list"},
		{name: "forbidden list on min percentage", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), forbidden}, named: "forbidden list"},
		{name: "empty forbidden list on zero tolerance", subtype: "sast", strategy: gatepolicy.StrategyZeroTolerance,
			opts: []gatepolicy.RuleOption{gatepolicy.WithForbidden([]string{})}, named: "forbidden list"},
		{name: "severity limit on min percentage", subtype: "coverage", strategy: gatepolicy.StrategyMinPercentage,
			opts: []gatepolicy.RuleOption{threshold(gatepolicy.ThresholdMin, 50), threshold(gatepolicy.ThresholdMaxError, 0)}, named: `"max_error"`},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := gatepolicy.NewRule(tcase.subtype, tcase.strategy, tcase.opts...)

			require.ErrorIs(t, err, gatepolicy.ErrInvalidRule)
			assert.Contains(t, err.Error(), tcase.named)
			assert.Contains(t, err.Error(), tcase.strategy)
		})
	}
}

func TestAThresholdIsRefusedWithTheNameTheContractGivesIt(t *testing.T) {
	tests := []struct {
		name      string
		threshold string
		want      string
	}{
		{name: "maxError", threshold: gatepolicy.ThresholdMaxError, want: "max_error"},
		{name: "maxWarning", threshold: gatepolicy.ThresholdMaxWarning, want: "max_warning"},
		{name: "maxNote", threshold: gatepolicy.ThresholdMaxNote, want: "max_note"},
		{name: "min", threshold: gatepolicy.ThresholdMin, want: "min"},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := gatepolicy.NewLimit(tcase.threshold, -1)

			require.Error(t, err)
			assert.Contains(t, err.Error(), `"`+tcase.want+`"`)
		})
	}
}

func TestARuleThatLacksAThresholdNamesItAsTheContractDoes(t *testing.T) {
	_, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		threshold(gatepolicy.ThresholdMaxError, 0), threshold(gatepolicy.ThresholdMaxNote, 0))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"max_warning"`)
	assert.NotContains(t, err.Error(), "maxWarning")
}
