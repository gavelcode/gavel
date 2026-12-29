package gatepolicy

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
)

const maxPercentage = 100

func (rule Rule) validate() error {
	if !slices.Contains(subjects, rule.subtype) {
		return fmt.Errorf("%w: unknown subject %q", ErrInvalidRule, rule.subtype)
	}
	if !slices.Contains(strategies, rule.strategy) {
		return fmt.Errorf("%w: unknown strategy %q", ErrInvalidRule, rule.strategy)
	}
	if !compatible(rule.subtype, rule.strategy) {
		return fmt.Errorf("%w: strategy %q does not apply to subject %q", ErrInvalidRule, rule.strategy, rule.subtype)
	}
	if err := rule.validateConditions(); err != nil {
		return err
	}
	if err := rule.validateParameters(); err != nil {
		return err
	}
	switch rule.strategy {
	case StrategyCountBySeverity:
		return rule.validateSeverityCounts()
	case StrategyMinPercentage, StrategyMinNewCodeCoverage:
		return rule.validatePercentage()
	case StrategyForbiddenList:
		if len(rule.forbidden) == 0 {
			return fmt.Errorf("%w: forbidden list must not be empty", ErrInvalidRule)
		}
	case StrategyMaxViolations:
		return rule.validateMaxViolations()
	}
	return nil
}

func (rule Rule) validateConditions() error {
	present := map[string]bool{
		ConditionMinResolved: rule.minResolved != nil,
		ConditionMinDelta:    rule.minDelta != nil,
	}
	for condition, subjects := range conditionSubjects {
		if present[condition] && !slices.Contains(subjects, rule.subtype) {
			return fmt.Errorf("%w: condition %q does not apply to subject %q", ErrInvalidRule, condition, rule.subtype)
		}
	}
	if rule.minDelta != nil && (math.IsNaN(*rule.minDelta) || math.IsInf(*rule.minDelta, 0)) {
		return fmt.Errorf("%w: condition %q must be a finite number", ErrInvalidRule, ConditionMinDelta)
	}
	return nil
}

func (rule Rule) validateParameters() error {
	for _, name := range slices.Sorted(maps.Keys(rule.thresholds)) {
		if !slices.Contains(strategyThresholds[rule.strategy], name) {
			return fmt.Errorf("%w: strategy %q does not use threshold %q", ErrInvalidRule, rule.strategy, Vocabulary{}.PublishedName(name))
		}
	}
	if rule.forbidden != nil && rule.strategy != StrategyForbiddenList {
		return fmt.Errorf("%w: strategy %q does not use a forbidden list", ErrInvalidRule, rule.strategy)
	}
	return nil
}

func (rule Rule) validateSeverityCounts() error {
	for _, name := range strategyThresholds[StrategyCountBySeverity] {
		value, found := rule.thresholds[name]
		if !found {
			return fmt.Errorf("%w: threshold %q is required", ErrInvalidRule, Vocabulary{}.PublishedName(name))
		}
		if err := validateCount(name, value); err != nil {
			return err
		}
	}
	return nil
}

func (rule Rule) validatePercentage() error {
	value, found := rule.thresholds[ThresholdMin]
	if !found {
		return fmt.Errorf("%w: threshold %q is required", ErrInvalidRule, ThresholdMin)
	}
	if math.IsNaN(value) || value < 0 || value > maxPercentage {
		return fmt.Errorf("%w: threshold %q must be between 0 and %d", ErrInvalidRule, ThresholdMin, maxPercentage)
	}
	return nil
}

func (rule Rule) validateMaxViolations() error {
	value, found := rule.thresholds[ThresholdMax]
	if !found {
		return fmt.Errorf("%w: threshold %q is required", ErrInvalidRule, ThresholdMax)
	}
	return validateCount(ThresholdMax, value)
}

type Limit struct {
	whole int
}

func NewLimit(name string, value float64) (Limit, error) {
	if err := validateCount(name, value); err != nil {
		return Limit{}, err
	}
	return Limit{whole: int(value)}, nil
}

func (limit Limit) Whole() int { return limit.whole }

func validateCount(name string, value float64) error {
	if math.IsNaN(value) || value != math.Trunc(value) || value < 0 || value > math.MaxInt32 {
		return fmt.Errorf("%w: threshold %q must be a whole number between 0 and %d", ErrInvalidRule, Vocabulary{}.PublishedName(name), math.MaxInt32)
	}
	return nil
}

func (Vocabulary) PublishedName(threshold string) string {
	var named strings.Builder
	for position, letter := range threshold {
		if unicode.IsUpper(letter) {
			if position > 0 {
				named.WriteByte('_')
			}
			letter = unicode.ToLower(letter)
		}
		named.WriteRune(letter)
	}
	return named.String()
}
