package projectregistry

import (
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

const (
	subtypeCodeQuality     = "code_quality"
	subtypeCoverage        = "coverage"
	subtypeNewCodeCoverage = "new_code_coverage"
	subtypeArchitecture    = "architecture"
	subtypeLicense         = "license"
)

func gateInputOf(rules []declaredproject.GateRule) gateinput.Input {
	input := gateinput.Input{Rules: make([]gateinput.RuleInput, 0, len(rules))}
	for _, rule := range rules {
		input.Rules = append(input.Rules, ruleInputOf(rule))
	}
	return input
}

func ruleInputOf(rule declaredproject.GateRule) gateinput.RuleInput {
	switch rule.Kind() {
	case declaredproject.KindFindings:
		return findingsInput(rule)
	case declaredproject.KindCoverage:
		return gateinput.RuleInput{
			Subtype:  subtypeCoverage,
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: rule.Min()}},
			MinDelta: rule.MinDelta(),
		}
	case declaredproject.KindNewCodeCoverage:
		return gateinput.RuleInput{
			Subtype:  subtypeNewCodeCoverage,
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinNewCodeCoverage, MinNewCodeCoverage: &gateinput.MinNewCodeCoverage{Min: rule.Min()}},
		}
	case declaredproject.KindArchitectureViolations:
		return gateinput.RuleInput{
			Subtype:     subtypeArchitecture,
			Strategy:    gateinput.StrategyInput{Type: gateinput.StrategyTypeMaxViolations, MaxViolations: &gateinput.MaxViolations{Max: rule.Max()}},
			MinResolved: rule.MinResolved(),
		}
	case declaredproject.KindLicense:
		return gateinput.RuleInput{
			Subtype:  subtypeLicense,
			Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeForbiddenList, ForbiddenList: &gateinput.ForbiddenList{Forbidden: rule.Forbidden()}},
		}
	default:
		return gateinput.RuleInput{Subtype: string(rule.Kind()), Strategy: gateinput.StrategyInput{Type: string(rule.Kind())}}
	}
}

func findingsInput(rule declaredproject.GateRule) gateinput.RuleInput {
	input := gateinput.RuleInput{
		Subtype:     subtypeCodeQuality,
		Strategy:    gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance},
		MinResolved: rule.MinResolved(),
	}
	if limits, counted := rule.SeverityLimits(); counted {
		input.Strategy = gateinput.StrategyInput{
			Type: gateinput.StrategyTypeCountBySeverity,
			CountBySeverity: &gateinput.CountBySeverity{
				MaxError:   ptrTo(limits.MaxError()),
				MaxWarning: ptrTo(limits.MaxWarning()),
				MaxNote:    ptrTo(limits.MaxNote()),
			},
		}
	}
	return input
}

func ptrTo[T any](value T) *T { return &value }

const (
	limitMaxError   = "max_error"
	limitMaxWarning = "max_warning"
	limitMaxNote    = "max_note"
	limitMax        = "max"
	limitMin        = "min"
)

func writtenLimits(rule declaredproject.GateRule) map[string]float64 {
	written := map[string]float64{}
	for name, value := range map[string]*int{limitMaxError: rule.MaxError(), limitMaxWarning: rule.MaxWarning(), limitMaxNote: rule.MaxNote(), limitMax: rule.Max()} {
		if value != nil {
			written[name] = float64(*value)
		}
	}
	if rule.Min() != nil {
		written[limitMin] = *rule.Min()
	}
	return written
}
