package gateinput_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func whole(value int) *int { return &value }

func percent(value float64) *float64 { return &value }

func ruleOf(subtype string, strategy gateinput.StrategyInput) gateinput.RuleInput {
	return gateinput.RuleInput{Subtype: subtype, Strategy: strategy}
}

func TestPolicyTranslatesEveryStrategy(t *testing.T) {
	minDelta := 5.0
	input := gateinput.Input{Rules: []gateinput.RuleInput{
		ruleOf("code_quality", gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance}),
		ruleOf("sast", gateinput.StrategyInput{
			Type:            gateinput.StrategyTypeCountBySeverity,
			CountBySeverity: &gateinput.CountBySeverity{MaxError: whole(0), MaxWarning: whole(5), MaxNote: whole(10)},
		}),
		{
			Subtype:  "coverage",
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: percent(80)}},
			MinDelta: &minDelta,
		},
		ruleOf("license", gateinput.StrategyInput{
			Type:          gateinput.StrategyTypeForbiddenList,
			ForbiddenList: &gateinput.ForbiddenList{Forbidden: []string{"GPL-3.0"}},
		}),
		ruleOf("architecture", gateinput.StrategyInput{
			Type:          gateinput.StrategyTypeMaxViolations,
			MaxViolations: &gateinput.MaxViolations{Max: whole(3)},
		}),
		ruleOf("new_code_coverage", gateinput.StrategyInput{
			Type:               gateinput.StrategyTypeMinNewCodeCoverage,
			MinNewCodeCoverage: &gateinput.MinNewCodeCoverage{Min: percent(70)},
		}),
	}}

	policy, err := input.Policy()

	require.NoError(t, err)
	require.Len(t, policy.Rules(), 6)
	assert.Equal(t, "coverage", policy.Rules()[2].Subtype())
	require.NotNil(t, policy.Rules()[2].MinDelta())
	assert.InDelta(t, 5.0, *policy.Rules()[2].MinDelta(), 0)
}

func TestPolicyOfNoRulesIsEmpty(t *testing.T) {
	policy, err := gateinput.Input{}.Policy()

	require.NoError(t, err)
	assert.Empty(t, policy.Rules())
}

func TestPolicyRejectsWhatTheGateCannotHold(t *testing.T) {
	tests := []struct {
		name string
		rule gateinput.RuleInput
	}{
		{name: "invalid subtype", rule: ruleOf("INVALID", gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance})},
		{name: "unknown strategy", rule: ruleOf("code_quality", gateinput.StrategyInput{Type: "nonsense"})},
		{name: "missing countBySeverity", rule: ruleOf("code_quality", gateinput.StrategyInput{Type: gateinput.StrategyTypeCountBySeverity})},
		{name: "missing minPercentage", rule: ruleOf("coverage", gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage})},
		{name: "missing forbiddenList", rule: ruleOf("license", gateinput.StrategyInput{Type: gateinput.StrategyTypeForbiddenList})},
		{name: "missing maxViolations", rule: ruleOf("architecture", gateinput.StrategyInput{Type: gateinput.StrategyTypeMaxViolations})},
		{name: "missing minNewCodeCoverage", rule: ruleOf("new_code_coverage", gateinput.StrategyInput{Type: gateinput.StrategyTypeMinNewCodeCoverage})},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := gateinput.Input{Rules: []gateinput.RuleInput{testCase.rule}}.Policy()

			require.Error(t, err)
			assert.ErrorIs(t, err, gateinput.ErrInvalidInput)
		})
	}
}

func TestPolicyNamesTheRuleThatCannotBeHeld(t *testing.T) {
	min := 150.0
	input := gateinput.Input{Rules: []gateinput.RuleInput{
		ruleOf("code_quality", gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance}),
		{
			Subtype:  "coverage",
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: &min}},
		},
	}}

	_, err := input.Policy()

	var broken *gateinput.RuleError
	require.ErrorAs(t, err, &broken)
	assert.Equal(t, 1, broken.Index())
	assert.Equal(t, "coverage", broken.Subtype())
	require.ErrorIs(t, broken.Cause(), gatepolicy.ErrInvalidRule)
	assert.Equal(t, `invalid gate policy rule: threshold "min" must be between 0 and 100`, broken.Cause().Error())
	require.ErrorIs(t, err, gateinput.ErrInvalidInput)
	assert.Equal(t, `invalid quality gate input: rules[1]: rule "coverage": `+broken.Cause().Error(), err.Error())
}

func TestPolicyRefusesAParameterThatWasNotGiven(t *testing.T) {
	tests := []struct {
		name    string
		subtype string
		input   gateinput.StrategyInput
		named   string
	}{
		{name: "min percentage without min", subtype: "coverage",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{}}, named: `"min" is required`},
		{name: "min new code coverage without min", subtype: "new_code_coverage",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinNewCodeCoverage, MinNewCodeCoverage: &gateinput.MinNewCodeCoverage{}}, named: `"min" is required`},
		{name: "max violations without max", subtype: "architecture",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeMaxViolations, MaxViolations: &gateinput.MaxViolations{}}, named: `"max" is required`},
		{name: "count by severity without max error", subtype: "code_quality",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeCountBySeverity,
				CountBySeverity: &gateinput.CountBySeverity{MaxWarning: whole(0), MaxNote: whole(0)}}, named: `"max_error" is required`},
		{name: "count by severity without max note", subtype: "code_quality",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeCountBySeverity,
				CountBySeverity: &gateinput.CountBySeverity{MaxError: whole(0), MaxWarning: whole(0)}}, named: `"max_note" is required`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := gateinput.Input{Rules: []gateinput.RuleInput{ruleOf(testCase.subtype, testCase.input)}}.Policy()

			var broken *gateinput.RuleError
			require.ErrorAs(t, err, &broken)
			assert.Equal(t, testCase.subtype, broken.Subtype())
			require.ErrorIs(t, err, gatepolicy.ErrInvalidRule)
			assert.Contains(t, err.Error(), testCase.named)
		})
	}
}

func TestPolicyAcceptsAnExplicitZero(t *testing.T) {
	input := gateinput.Input{Rules: []gateinput.RuleInput{
		ruleOf("coverage", gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: percent(0)}}),
	}}

	policy, err := input.Policy()

	require.NoError(t, err)
	assert.Equal(t, map[string]float64{gatepolicy.ThresholdMin: 0}, policy.Rules()[0].Thresholds())
}

func TestPolicyRefusesTheParametersOfAnotherStrategy(t *testing.T) {
	tests := []struct {
		name    string
		subtype string
		input   gateinput.StrategyInput
		named   string
	}{
		{name: "min percentage under zero tolerance", subtype: "code_quality",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance, MinPercentage: &gateinput.MinPercentage{Min: percent(50)}}, named: "min_percentage"},
		{name: "empty count by severity under zero tolerance", subtype: "code_quality",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance, CountBySeverity: &gateinput.CountBySeverity{}}, named: "count_by_severity"},
		{name: "max violations under min percentage", subtype: "coverage",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: percent(50)},
				MaxViolations: &gateinput.MaxViolations{Max: whole(1)}}, named: "max_violations"},
		{name: "empty forbidden list under min new code coverage", subtype: "new_code_coverage",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinNewCodeCoverage, MinNewCodeCoverage: &gateinput.MinNewCodeCoverage{Min: percent(50)},
				ForbiddenList: &gateinput.ForbiddenList{Forbidden: []string{}}}, named: "forbidden_list"},
		{name: "min new code coverage under min percentage", subtype: "coverage",
			input: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: percent(50)},
				MinNewCodeCoverage: &gateinput.MinNewCodeCoverage{Min: percent(50)}}, named: "min_new_code_coverage"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := gateinput.Input{Rules: []gateinput.RuleInput{ruleOf(testCase.subtype, testCase.input)}}.Policy()

			var broken *gateinput.RuleError
			require.ErrorAs(t, err, &broken)
			assert.Equal(t, testCase.subtype, broken.Subtype())
			require.ErrorIs(t, err, gateinput.ErrInvalidInput)
			assert.Contains(t, err.Error(), testCase.named)
			assert.Contains(t, err.Error(), "does not belong")
		})
	}
}

func TestCountOfNamesTheLimitAndSaysWhatTheGateRefuses(t *testing.T) {
	tests := map[string]float64{"a fraction": 1.5, "a negative": -1, "more than the server holds": 2147483648}
	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := gateinput.CountOf("maxError", value)

			require.ErrorIs(t, err, gatepolicy.ErrInvalidRule)
			assert.EqualError(t, err, `limit max_error: invalid gate policy rule: threshold "max_error" must be a whole number between 0 and 2147483647`)
		})
	}
	whole, err := gateinput.CountOf("max_warning", 7)
	require.NoError(t, err)
	assert.Equal(t, 7, whole)
}
