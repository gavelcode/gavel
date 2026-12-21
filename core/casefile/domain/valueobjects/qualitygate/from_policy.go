package qualitygate

import (
	"fmt"
	"math"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func FromPolicy(policy gatepolicy.Policy) (Gate, error) {
	policyRules := policy.Rules()
	rules := make([]Rule, 0, len(policyRules))
	for _, policyRule := range policyRules {
		rule, err := ruleFromPolicy(policyRule)
		if err != nil {
			return Gate{}, fmt.Errorf("rule %q: %w", policyRule.Subtype(), err)
		}
		rules = append(rules, rule)
	}
	return NewGate(rules)
}

func ruleFromPolicy(policyRule gatepolicy.Rule) (Rule, error) {
	subtype, err := evidence.NewSubtype(policyRule.Subtype())
	if err != nil {
		return Rule{}, err
	}
	strategy, err := strategyFromPolicy(policyRule)
	if err != nil {
		return Rule{}, err
	}
	var opts []RuleOption
	if minResolved := policyRule.MinResolved(); minResolved != nil {
		opts = append(opts, WithMinResolved(*minResolved))
	}
	if minDelta := policyRule.MinDelta(); minDelta != nil {
		opts = append(opts, WithMinDelta(*minDelta))
	}
	return NewRule(subtype, strategy, opts...)
}

func strategyFromPolicy(policyRule gatepolicy.Rule) (Strategy, error) {
	switch policyRule.Strategy() {
	case gatepolicy.StrategyZeroTolerance:
		return NewZeroTolerance(), nil
	case gatepolicy.StrategyCountBySeverity:
		maxError, err := optionalCount(policyRule, gatepolicy.ThresholdMaxError)
		if err != nil {
			return nil, err
		}
		maxWarning, err := optionalCount(policyRule, gatepolicy.ThresholdMaxWarning)
		if err != nil {
			return nil, err
		}
		maxNote, err := optionalCount(policyRule, gatepolicy.ThresholdMaxNote)
		if err != nil {
			return nil, err
		}
		return NewCountBySeverity(maxError, maxWarning, maxNote)
	case gatepolicy.StrategyMinPercentage:
		min, err := requiredThreshold(policyRule, gatepolicy.ThresholdMin)
		if err != nil {
			return nil, err
		}
		return NewMinPercentage(min)
	case gatepolicy.StrategyForbiddenList:
		return NewForbiddenList(policyRule.Forbidden())
	case gatepolicy.StrategyMaxViolations:
		max, err := requiredThreshold(policyRule, gatepolicy.ThresholdMax)
		if err != nil {
			return nil, err
		}
		count, err := asCount(gatepolicy.ThresholdMax, max)
		if err != nil {
			return nil, err
		}
		return NewMaxViolations(count)
	case gatepolicy.StrategyMinNewCodeCoverage:
		min, err := requiredThreshold(policyRule, gatepolicy.ThresholdMin)
		if err != nil {
			return nil, err
		}
		return NewMinNewCodeCoverage(min)
	default:
		return nil, fmt.Errorf("%w: unknown strategy %q", ErrInvalidRule, policyRule.Strategy())
	}
}

func requiredThreshold(policyRule gatepolicy.Rule, name string) (float64, error) {
	value, ok := policyRule.Threshold(name)
	if !ok {
		return 0, fmt.Errorf("%w: strategy %q requires threshold %q", ErrInvalidRule, policyRule.Strategy(), name)
	}
	return value, nil
}

func optionalCount(policyRule gatepolicy.Rule, name string) (int, error) {
	value, ok := policyRule.Threshold(name)
	if !ok {
		return 0, nil
	}
	return asCount(name, value)
}

func asCount(name string, value float64) (int, error) {
	if value != math.Trunc(value) || math.Abs(value) > math.MaxInt32 {
		return 0, fmt.Errorf("%w: threshold %q must be a whole number", ErrInvalidRule, name)
	}
	return int(value), nil
}
