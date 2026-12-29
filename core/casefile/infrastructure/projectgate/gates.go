package projectgate

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ preparegate.ProjectGates = (*Gates)(nil)

type Gates struct {
	update *updatequalitygate.Handler
}

func New(update *updatequalitygate.Handler) *Gates {
	if update == nil {
		panic("projectgate: updatequalitygate handler must not be nil")
	}
	return &Gates{update: update}
}

func (g *Gates) Enforce(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, gate sendtoserver.Gate) error {
	input, err := inputOf(gate)
	if err != nil {
		return fmt.Errorf("quality gate input: %w", err)
	}
	cmd, err := updatequalitygate.NewCommand(tenantID.String(), projectID.String(), input)
	if err != nil {
		return fmt.Errorf("quality gate command: %w", err)
	}
	if _, err := g.update.Execute(ctx, cmd); err != nil {
		return fmt.Errorf("enforce quality gate: %w", err)
	}
	return nil
}

func inputOf(gate sendtoserver.Gate) (gateinput.Input, error) {
	rules := make([]gateinput.RuleInput, 0, len(gate.Rules))
	for _, rule := range gate.Rules {
		strategy, err := strategyOf(rule)
		if err != nil {
			return gateinput.Input{}, fmt.Errorf("rule %q: %w", rule.Subtype, err)
		}
		rules = append(rules, gateinput.RuleInput{
			Subtype:     rule.Subtype,
			Strategy:    strategy,
			MinResolved: rule.MinResolved,
			MinDelta:    rule.MinDelta,
		})
	}
	return gateinput.Input{Rules: rules}, nil
}

func strategyOf(rule sendtoserver.GateRule) (gateinput.StrategyInput, error) {
	strategy := gateinput.StrategyInput{Type: rule.Strategy}
	switch rule.Strategy {
	case gateinput.StrategyTypeCountBySeverity:
		maxError, err := count(rule.Thresholds, "maxError")
		if err != nil {
			return gateinput.StrategyInput{}, err
		}
		maxWarning, err := count(rule.Thresholds, "maxWarning")
		if err != nil {
			return gateinput.StrategyInput{}, err
		}
		maxNote, err := count(rule.Thresholds, "maxNote")
		if err != nil {
			return gateinput.StrategyInput{}, err
		}
		strategy.CountBySeverity = &gateinput.CountBySeverity{MaxError: maxError, MaxWarning: maxWarning, MaxNote: maxNote}
	case gateinput.StrategyTypeMinPercentage:
		strategy.MinPercentage = &gateinput.MinPercentage{Min: number(rule.Thresholds, "min")}
	case gateinput.StrategyTypeForbiddenList:
		strategy.ForbiddenList = &gateinput.ForbiddenList{Forbidden: rule.Forbidden}
	case gateinput.StrategyTypeMaxViolations:
		max, err := count(rule.Thresholds, "max")
		if err != nil {
			return gateinput.StrategyInput{}, err
		}
		strategy.MaxViolations = &gateinput.MaxViolations{Max: max}
	case gateinput.StrategyTypeMinNewCodeCoverage:
		strategy.MinNewCodeCoverage = &gateinput.MinNewCodeCoverage{Min: number(rule.Thresholds, "min")}
	}
	return strategy, nil
}

func number(thresholds map[string]float64, name string) *float64 {
	value, given := thresholds[name]
	if !given {
		return nil
	}
	return &value
}

func count(thresholds map[string]float64, name string) (*int, error) {
	value, given := thresholds[name]
	if !given {
		return nil, nil
	}
	whole, err := gateinput.CountOf(name, value)
	if err != nil {
		return nil, fmt.Errorf("read the limit of the gate: %w", err)
	}
	return &whole, nil
}
