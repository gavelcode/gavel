package getpolicy

import "github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"

func gateRulesOf(policy gatepolicy.Policy) []GateRule {
	rules := policy.Rules()
	gateRules := make([]GateRule, 0, len(rules))
	for _, rule := range rules {
		gateRules = append(gateRules, GateRule{
			Subtype:     rule.Subtype(),
			Strategy:    rule.Strategy(),
			Thresholds:  rule.Thresholds(),
			Forbidden:   rule.Forbidden(),
			MinResolved: rule.MinResolved(),
			MinDelta:    rule.MinDelta(),
		})
	}
	return gateRules
}
