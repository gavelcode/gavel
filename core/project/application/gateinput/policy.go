package gateinput

import (
	"fmt"
	"slices"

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
	if !slices.Contains((gatepolicy.Vocabulary{}).Strategies(), input.Type) {
		return nil, fmt.Errorf("unknown strategy type %q", input.Type)
	}
	if err := input.refuseForeignPayloads(); err != nil {
		return nil, err
	}
	switch input.Type {
	case StrategyTypeCountBySeverity:
		if input.CountBySeverity == nil {
			return nil, fmt.Errorf("%s requires count_by_severity payload", input.Type)
		}
		return presentThresholds(
			threshold{gatepolicy.ThresholdMaxError, wholeNumber(input.CountBySeverity.MaxError)},
			threshold{gatepolicy.ThresholdMaxWarning, wholeNumber(input.CountBySeverity.MaxWarning)},
			threshold{gatepolicy.ThresholdMaxNote, wholeNumber(input.CountBySeverity.MaxNote)},
		), nil
	case StrategyTypeMinPercentage:
		if input.MinPercentage == nil {
			return nil, fmt.Errorf("%s requires min_percentage payload", input.Type)
		}
		return presentThresholds(threshold{gatepolicy.ThresholdMin, input.MinPercentage.Min}), nil
	case StrategyTypeForbiddenList:
		if input.ForbiddenList == nil {
			return nil, fmt.Errorf("%s requires forbidden_list payload", input.Type)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithForbidden(input.ForbiddenList.Forbidden)}, nil
	case StrategyTypeMaxViolations:
		if input.MaxViolations == nil {
			return nil, fmt.Errorf("%s requires max_violations payload", input.Type)
		}
		return presentThresholds(threshold{gatepolicy.ThresholdMax, wholeNumber(input.MaxViolations.Max)}), nil
	case StrategyTypeMinNewCodeCoverage:
		if input.MinNewCodeCoverage == nil {
			return nil, fmt.Errorf("%s requires min_new_code_coverage payload", input.Type)
		}
		return presentThresholds(threshold{gatepolicy.ThresholdMin, input.MinNewCodeCoverage.Min}), nil
	default:
		return nil, nil
	}
}

type threshold struct {
	name  string
	value *float64
}

func presentThresholds(thresholds ...threshold) []gatepolicy.RuleOption {
	opts := make([]gatepolicy.RuleOption, 0, len(thresholds))
	for _, given := range thresholds {
		if given.value != nil {
			opts = append(opts, gatepolicy.WithThreshold(given.name, *given.value))
		}
	}
	return opts
}

func wholeNumber(value *int) *float64 {
	if value == nil {
		return nil
	}
	converted := float64(*value)
	return &converted
}

func CountOf(name string, value float64) (int, error) {
	limit, err := gatepolicy.NewLimit(name, value)
	if err != nil {
		return 0, fmt.Errorf("limit %s: %w", gatepolicy.Vocabulary{}.PublishedName(name), err)
	}
	return limit.Whole(), nil
}
