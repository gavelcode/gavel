package gatepolicy

import (
	"fmt"
	"slices"
)

type Policy struct {
	rules []Rule
}

func NewPolicy(rules []Rule) (Policy, error) {
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		if rule.subtype == "" || rule.strategy == "" {
			return Policy{}, fmt.Errorf("%w: every rule needs a subtype and a strategy", ErrInvalidPolicy)
		}
		if _, duplicate := seen[rule.subtype]; duplicate {
			return Policy{}, fmt.Errorf("%w: duplicate subtype %q", ErrInvalidPolicy, rule.subtype)
		}
		seen[rule.subtype] = struct{}{}
	}
	return Policy{rules: slices.Clone(rules)}, nil
}

func (p Policy) Rules() []Rule {
	return slices.Clone(p.rules)
}

func (p Policy) GateDecided(stored bool) bool {
	return stored || len(p.rules) > 0
}

func (p Policy) Equal(other Policy) bool {
	if len(p.rules) != len(other.rules) {
		return false
	}
	bySubtype := make(map[string]Rule, len(p.rules))
	for _, rule := range p.rules {
		bySubtype[rule.subtype] = rule
	}
	for _, rule := range other.rules {
		mine, ok := bySubtype[rule.subtype]
		if !ok || !mine.Equal(rule) {
			return false
		}
	}
	return true
}
