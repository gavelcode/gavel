package gateinput_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func ruleOf(subtype string, strategy gateinput.StrategyInput) gateinput.RuleInput {
	return gateinput.RuleInput{Subtype: subtype, Strategy: strategy}
}

func TestPolicyTranslatesEveryStrategy(t *testing.T) {
	minDelta := 5.0
	input := gateinput.Input{Rules: []gateinput.RuleInput{
		ruleOf("code_quality", gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance}),
		ruleOf("sast", gateinput.StrategyInput{
			Type:            gateinput.StrategyTypeCountBySeverity,
			CountBySeverity: &gateinput.CountBySeverity{MaxError: 0, MaxWarning: 5, MaxNote: 10},
		}),
		{
			Subtype:  "coverage",
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: 80}},
			MinDelta: &minDelta,
		},
		ruleOf("license", gateinput.StrategyInput{
			Type:          gateinput.StrategyTypeForbiddenList,
			ForbiddenList: &gateinput.ForbiddenList{Forbidden: []string{"GPL-3.0"}},
		}),
		ruleOf("architecture", gateinput.StrategyInput{
			Type:          gateinput.StrategyTypeMaxViolations,
			MaxViolations: &gateinput.MaxViolations{Max: 3},
		}),
		ruleOf("new_code_coverage", gateinput.StrategyInput{
			Type:               gateinput.StrategyTypeMinNewCodeCoverage,
			MinNewCodeCoverage: &gateinput.MinNewCodeCoverage{Min: 70},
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
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: min}},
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
