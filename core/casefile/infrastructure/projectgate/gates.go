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
	cmd, err := updatequalitygate.NewCommand(tenantID.String(), projectID.String(), inputOf(gate))
	if err != nil {
		return fmt.Errorf("quality gate command: %w", err)
	}
	if _, err := g.update.Execute(ctx, cmd); err != nil {
		return fmt.Errorf("enforce quality gate: %w", err)
	}
	return nil
}

func inputOf(gate sendtoserver.Gate) gateinput.Input {
	rules := make([]gateinput.RuleInput, 0, len(gate.Rules))
	for _, rule := range gate.Rules {
		rules = append(rules, gateinput.RuleInput{
			Subtype:     rule.Subtype,
			Strategy:    strategyOf(rule),
			MinResolved: rule.MinResolved,
			MinDelta:    rule.MinDelta,
		})
	}
	return gateinput.Input{Rules: rules}
}

func strategyOf(rule sendtoserver.GateRule) gateinput.StrategyInput {
	strategy := gateinput.StrategyInput{Type: rule.Strategy}
	switch rule.Strategy {
	case gateinput.StrategyTypeCountBySeverity:
		strategy.CountBySeverity = &gateinput.CountBySeverity{
			MaxError:   count(rule.Thresholds, "maxError"),
			MaxWarning: count(rule.Thresholds, "maxWarning"),
			MaxNote:    count(rule.Thresholds, "maxNote"),
		}
	case gateinput.StrategyTypeMinPercentage:
		strategy.MinPercentage = &gateinput.MinPercentage{Min: number(rule.Thresholds, "min")}
	case gateinput.StrategyTypeForbiddenList:
		strategy.ForbiddenList = &gateinput.ForbiddenList{Forbidden: rule.Forbidden}
	case gateinput.StrategyTypeMaxViolations:
		strategy.MaxViolations = &gateinput.MaxViolations{Max: count(rule.Thresholds, "max")}
	case gateinput.StrategyTypeMinNewCodeCoverage:
		strategy.MinNewCodeCoverage = &gateinput.MinNewCodeCoverage{Min: number(rule.Thresholds, "min")}
	}
	return strategy
}

func number(thresholds map[string]float64, name string) *float64 {
	value, given := thresholds[name]
	if !given {
		return nil
	}
	return &value
}

func count(thresholds map[string]float64, name string) *int {
	value, given := thresholds[name]
	if !given {
		return nil
	}
	whole := int(value)
	return &whole
}
