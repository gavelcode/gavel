package gateinput

import (
	"fmt"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func (input Input) Policy() (gatepolicy.Policy, error) {
	policy, err := input.toPolicy()
	if err != nil {
		return gatepolicy.Policy{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return policy, nil
}

func (input Input) toPolicy() (gatepolicy.Policy, error) {
	rules := make([]gatepolicy.Rule, 0, len(input.Rules))
	for i, r := range input.Rules {
		rule, err := toPolicyRule(i, r)
		if err != nil {
			return gatepolicy.Policy{}, err
		}
		rules = append(rules, rule)
	}
	policy, err := gatepolicy.NewPolicy(rules)
	if err != nil {
		return gatepolicy.Policy{}, fmt.Errorf("build gate policy: %w", err)
	}
	return policy, nil
}

func toPolicyRule(index int, input RuleInput) (gatepolicy.Rule, error) {
	opts, err := strategyOptions(input.Strategy)
	if err != nil {
		return gatepolicy.Rule{}, &RuleError{index: index, subtype: input.Subtype, cause: fmt.Errorf("strategy: %w", err)}
	}
	if input.MinResolved != nil {
		opts = append(opts, gatepolicy.WithMinResolved(*input.MinResolved))
	}
	if input.MinDelta != nil {
		opts = append(opts, gatepolicy.WithMinDelta(*input.MinDelta))
	}
	rule, err := gatepolicy.NewRule(input.Subtype, input.Strategy.Type, opts...)
	if err != nil {
		return gatepolicy.Rule{}, &RuleError{index: index, subtype: input.Subtype, cause: err}
	}
	return rule, nil
}

func strategyOptions(input StrategyInput) ([]gatepolicy.RuleOption, error) {
	switch input.Type {
	case StrategyTypeCountBySeverity:
		if input.CountBySeverity == nil {
			return nil, fmt.Errorf("%s requires countBySeverity payload", input.Type)
		}
		return []gatepolicy.RuleOption{
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, float64(input.CountBySeverity.MaxError)),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, float64(input.CountBySeverity.MaxWarning)),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, float64(input.CountBySeverity.MaxNote)),
		}, nil
	case StrategyTypeZeroTolerance:
		return nil, nil
	case StrategyTypeMinPercentage:
		if input.MinPercentage == nil {
			return nil, fmt.Errorf("%s requires minPercentage payload", input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, input.MinPercentage.Min)}, nil
	case StrategyTypeForbiddenList:
		if input.ForbiddenList == nil {
			return nil, fmt.Errorf("%s requires forbiddenList payload", input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithForbidden(input.ForbiddenList.Forbidden)}, nil
	case StrategyTypeMaxViolations:
		if input.MaxViolations == nil {
			return nil, fmt.Errorf("%s requires maxViolations payload", input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMax, float64(input.MaxViolations.Max))}, nil
	case StrategyTypeMinNewCodeCoverage:
		if input.MinNewCodeCoverage == nil {
			return nil, fmt.Errorf("%s requires minNewCodeCoverage payload", input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, input.MinNewCodeCoverage.Min)}, nil
	default:
		return nil, fmt.Errorf("unknown strategy type %q", input.Type)
	}
}
