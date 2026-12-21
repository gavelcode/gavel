package updatequalitygate

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func toPolicy(input Input) (gatepolicy.Policy, error) {
	rules := make([]gatepolicy.Rule, 0, len(input.Rules))
	for i, r := range input.Rules {
		rule, err := toPolicyRule(r)
		if err != nil {
			return gatepolicy.Policy{}, fmt.Errorf("rules[%d]: %w", i, err)
		}
		rules = append(rules, rule)
	}
	policy, err := gatepolicy.NewPolicy(rules)
	if err != nil {
		return gatepolicy.Policy{}, err
	}
	if _, err := qualitygate.FromPolicy(policy); err != nil {
		return gatepolicy.Policy{}, err
	}
	return policy, nil
}

func toPolicyRule(input RuleInput) (gatepolicy.Rule, error) {
	opts, err := strategyOptions(input.Strategy)
	if err != nil {
		return gatepolicy.Rule{}, fmt.Errorf("strategy: %w", err)
	}
	if input.MinResolved != nil {
		opts = append(opts, gatepolicy.WithMinResolved(*input.MinResolved))
	}
	if input.MinDelta != nil {
		opts = append(opts, gatepolicy.WithMinDelta(*input.MinDelta))
	}
	return gatepolicy.NewRule(input.Subtype, input.Strategy.Type, opts...)
}

func strategyOptions(input StrategyInput) ([]gatepolicy.RuleOption, error) {
	switch input.Type {
	case StrategyTypeCountBySeverity:
		if input.CountBySeverity == nil {
			return nil, fmt.Errorf("%w: %s requires countBySeverity payload", ErrInvalidCommand, input.Type)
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
			return nil, fmt.Errorf("%w: %s requires minPercentage payload", ErrInvalidCommand, input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, input.MinPercentage.Min)}, nil
	case StrategyTypeForbiddenList:
		if input.ForbiddenList == nil {
			return nil, fmt.Errorf("%w: %s requires forbiddenList payload", ErrInvalidCommand, input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithForbidden(input.ForbiddenList.Forbidden)}, nil
	case StrategyTypeMaxViolations:
		if input.MaxViolations == nil {
			return nil, fmt.Errorf("%w: %s requires maxViolations payload", ErrInvalidCommand, input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMax, float64(input.MaxViolations.Max))}, nil
	case StrategyTypeMinNewCodeCoverage:
		if input.MinNewCodeCoverage == nil {
			return nil, fmt.Errorf("%w: %s requires minNewCodeCoverage payload", ErrInvalidCommand, input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMin, input.MinNewCodeCoverage.Min)}, nil
	default:
		return nil, fmt.Errorf("%w: unknown strategy type %q", ErrInvalidCommand, input.Type)
	}
}
