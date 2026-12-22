package projectpolicy

import (
	"fmt"
	"math"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
)

func gateFromRules(gateRules []getpolicy.GateRule) (qualitygate.Gate, error) {
	rules := make([]qualitygate.Rule, 0, len(gateRules))
	for _, gateRule := range gateRules {
		rule, err := ruleFrom(gateRule)
		if err != nil {
			return qualitygate.Gate{}, fmt.Errorf("rule %q: %w", gateRule.Subtype, err)
		}
		rules = append(rules, rule)
	}
	gate, err := qualitygate.NewGate(rules)
	if err != nil {
		return qualitygate.Gate{}, fmt.Errorf("new gate: %w", err)
	}
	return gate, nil
}

func ruleFrom(gateRule getpolicy.GateRule) (qualitygate.Rule, error) {
	subtype, err := evidence.NewSubtype(gateRule.Subtype)
	if err != nil {
		return qualitygate.Rule{}, fmt.Errorf("subtype: %w", err)
	}
	strategy, err := strategyFrom(gateRule)
	if err != nil {
		return qualitygate.Rule{}, fmt.Errorf("strategy: %w", err)
	}
	var opts []qualitygate.RuleOption
	if gateRule.MinResolved != nil {
		opts = append(opts, qualitygate.WithMinResolved(*gateRule.MinResolved))
	}
	if gateRule.MinDelta != nil {
		opts = append(opts, qualitygate.WithMinDelta(*gateRule.MinDelta))
	}
	rule, err := qualitygate.NewRule(subtype, strategy, opts...)
	if err != nil {
		return qualitygate.Rule{}, fmt.Errorf("new rule: %w", err)
	}
	return rule, nil
}

func strategyFrom(gateRule getpolicy.GateRule) (qualitygate.Strategy, error) {
	switch gateRule.Strategy {
	case getpolicy.StrategyZeroTolerance:
		return qualitygate.NewZeroTolerance(), nil
	case getpolicy.StrategyCountBySeverity:
		maxError, err := optionalCount(gateRule, getpolicy.ThresholdMaxError)
		if err != nil {
			return nil, err
		}
		maxWarning, err := optionalCount(gateRule, getpolicy.ThresholdMaxWarning)
		if err != nil {
			return nil, err
		}
		maxNote, err := optionalCount(gateRule, getpolicy.ThresholdMaxNote)
		if err != nil {
			return nil, err
		}
		strategy, err := qualitygate.NewCountBySeverity(maxError, maxWarning, maxNote)
		if err != nil {
			return nil, fmt.Errorf("count by severity: %w", err)
		}
		return strategy, nil
	case getpolicy.StrategyMinPercentage:
		min, err := requiredThreshold(gateRule, getpolicy.ThresholdMin)
		if err != nil {
			return nil, err
		}
		strategy, err := qualitygate.NewMinPercentage(min)
		if err != nil {
			return nil, fmt.Errorf("min percentage: %w", err)
		}
		return strategy, nil
	case getpolicy.StrategyForbiddenList:
		strategy, err := qualitygate.NewForbiddenList(gateRule.Forbidden)
		if err != nil {
			return nil, fmt.Errorf("forbidden list: %w", err)
		}
		return strategy, nil
	case getpolicy.StrategyMaxViolations:
		max, err := requiredThreshold(gateRule, getpolicy.ThresholdMax)
		if err != nil {
			return nil, err
		}
		count, err := asCount(getpolicy.ThresholdMax, max)
		if err != nil {
			return nil, err
		}
		strategy, err := qualitygate.NewMaxViolations(count)
		if err != nil {
			return nil, fmt.Errorf("max violations: %w", err)
		}
		return strategy, nil
	case getpolicy.StrategyMinNewCodeCoverage:
		min, err := requiredThreshold(gateRule, getpolicy.ThresholdMin)
		if err != nil {
			return nil, err
		}
		strategy, err := qualitygate.NewMinNewCodeCoverage(min)
		if err != nil {
			return nil, fmt.Errorf("min new code coverage: %w", err)
		}
		return strategy, nil
	default:
		return nil, fmt.Errorf("%w: unknown strategy %q", qualitygate.ErrInvalidRule, gateRule.Strategy)
	}
}

func requiredThreshold(gateRule getpolicy.GateRule, name string) (float64, error) {
	value, ok := gateRule.Thresholds[name]
	if !ok {
		return 0, fmt.Errorf("%w: strategy %q requires threshold %q", qualitygate.ErrInvalidRule, gateRule.Strategy, name)
	}
	return value, nil
}

func optionalCount(gateRule getpolicy.GateRule, name string) (int, error) {
	value, ok := gateRule.Thresholds[name]
	if !ok {
		return 0, nil
	}
	return asCount(name, value)
}

func asCount(name string, value float64) (int, error) {
	if value != math.Trunc(value) || math.Abs(value) > math.MaxInt32 {
		return 0, fmt.Errorf("%w: threshold %q must be a whole number", qualitygate.ErrInvalidRule, name)
	}
	return int(value), nil
}
