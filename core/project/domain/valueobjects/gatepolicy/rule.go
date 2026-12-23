package gatepolicy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type Rule struct {
	subtype     string
	strategy    string
	thresholds  map[string]float64
	forbidden   []string
	minResolved *int
	minDelta    *float64
}

type RuleOption func(*Rule) error

func WithThreshold(name string, value float64) RuleOption {
	return func(rule *Rule) error {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%w: threshold name must not be blank", ErrInvalidRule)
		}
		if rule.thresholds == nil {
			rule.thresholds = make(map[string]float64)
		}
		rule.thresholds[name] = value
		return nil
	}
}

func WithForbidden(values []string) RuleOption {
	return func(rule *Rule) error {
		rule.forbidden = cleanForbidden(values)
		return nil
	}
}

func WithMinResolved(n int) RuleOption {
	return func(rule *Rule) error {
		if n < 0 {
			return fmt.Errorf("%w: minResolved must not be negative", ErrInvalidRule)
		}
		rule.minResolved = &n
		return nil
	}
}

func WithMinDelta(d float64) RuleOption {
	return func(rule *Rule) error {
		rule.minDelta = &d
		return nil
	}
}

func NewRule(subtype, strategy string, opts ...RuleOption) (Rule, error) {
	if strings.TrimSpace(subtype) == "" {
		return Rule{}, fmt.Errorf("%w: subtype must not be blank", ErrInvalidRule)
	}
	if strings.TrimSpace(strategy) == "" {
		return Rule{}, fmt.Errorf("%w: strategy must not be blank", ErrInvalidRule)
	}
	rule := Rule{subtype: subtype, strategy: strategy}
	for _, opt := range opts {
		if err := opt(&rule); err != nil {
			return Rule{}, err
		}
	}
	if err := rule.validate(); err != nil {
		return Rule{}, err
	}
	return rule, nil
}

func (rule Rule) Subtype() string  { return rule.subtype }
func (rule Rule) Strategy() string { return rule.strategy }

func (rule Rule) Threshold(name string) (float64, bool) {
	value, ok := rule.thresholds[name]
	return value, ok
}

func (rule Rule) Thresholds() map[string]float64 {
	return maps.Clone(rule.thresholds)
}

func (rule Rule) Forbidden() []string {
	return slices.Clone(rule.forbidden)
}

func (rule Rule) MinResolved() *int {
	if rule.minResolved == nil {
		return nil
	}
	v := *rule.minResolved
	return &v
}

func (rule Rule) MinDelta() *float64 {
	if rule.minDelta == nil {
		return nil
	}
	v := *rule.minDelta
	return &v
}

func (rule Rule) Equal(other Rule) bool {
	return rule.subtype == other.subtype &&
		rule.strategy == other.strategy &&
		maps.Equal(rule.thresholds, other.thresholds) &&
		sameMembers(rule.forbidden, other.forbidden) &&
		ptrEqual(rule.minResolved, other.minResolved) &&
		ptrEqual(rule.minDelta, other.minDelta)
}

func cleanForbidden(values []string) []string {
	cleaned := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if _, repeated := seen[trimmed]; trimmed == "" || repeated {
			continue
		}
		seen[trimmed] = struct{}{}
		cleaned = append(cleaned, trimmed)
	}
	return cleaned
}

func sameMembers(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	set := make(map[string]struct{}, len(left))
	for _, value := range left {
		set[value] = struct{}{}
	}
	for _, value := range right {
		if _, found := set[value]; !found {
			return false
		}
	}
	return true
}

func ptrEqual[T comparable](current, other *T) bool {
	if current == nil || other == nil {
		return current == other
	}
	return *current == *other
}
