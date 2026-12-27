package gavelserver

import (
	"context"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	gavelapi "github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
)

func (c *Client) PublishedGate(ctx context.Context, projectKey string) (sendtoserver.Gate, error) {
	resp, err := c.api.GetProjectWithResponse(ctx, gavelapi.ProjectKey(projectKey))
	if err != nil {
		return sendtoserver.Gate{}, fmt.Errorf("request: %w", err)
	}
	if resp.StatusCode() == http.StatusNotFound {
		return sendtoserver.Gate{}, fmt.Errorf("project %s: status 404: %w", projectKey, preparegate.ErrProjectNotOnServer)
	}
	if resp.JSON200 == nil {
		return sendtoserver.Gate{}, fmt.Errorf("status %d%s", resp.StatusCode(), problemText(resp.Body))
	}
	rules := make([]sendtoserver.GateRule, 0, len(resp.JSON200.QualityGateRules))
	for _, published := range resp.JSON200.QualityGateRules {
		rule, err := ruleFromWire(published)
		if err != nil {
			return sendtoserver.Gate{}, err
		}
		rules = append(rules, rule)
	}
	return sendtoserver.Gate{Rules: rules}, nil
}

func ruleFromWire(published gavelapi.ProjectRuleView) (sendtoserver.GateRule, error) {
	rule := sendtoserver.GateRule{Subtype: published.Subtype, Strategy: string(published.Strategy.Type), MinDelta: published.MinDelta}
	if published.MinResolved != nil {
		minResolved := int(*published.MinResolved)
		rule.MinResolved = &minResolved
	}
	if published.Strategy.Type == "" {
		return sendtoserver.GateRule{}, fmt.Errorf("%w: the rule %s of strategy %s has no thresholds: update the server, or judge without --server", preparegate.ErrGateNotPublished, published.Subtype, published.StrategyType)
	}
	strategy := published.Strategy
	switch strategy.Type {
	case gavelapi.ZeroTolerance:
	case gavelapi.CountBySeverity:
		if strategy.CountBySeverity == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		rule.Thresholds = map[string]float64{
			"maxError":   float64(strategy.CountBySeverity.MaxError),
			"maxWarning": float64(strategy.CountBySeverity.MaxWarning),
			"maxNote":    float64(strategy.CountBySeverity.MaxNote),
		}
	case gavelapi.MinPercentage:
		if strategy.MinPercentage == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		rule.Thresholds = map[string]float64{"min": strategy.MinPercentage.Min}
	case gavelapi.ForbiddenList:
		if strategy.ForbiddenList == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		rule.Forbidden = append([]string{}, strategy.ForbiddenList.Forbidden...)
	case gavelapi.MaxViolations:
		if strategy.MaxViolations == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		rule.Thresholds = map[string]float64{"max": float64(strategy.MaxViolations.Max)}
	case gavelapi.MinNewCodeCoverage:
		if strategy.MinNewCodeCoverage == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		rule.Thresholds = map[string]float64{"min": strategy.MinNewCodeCoverage.Min}
	default:
		return sendtoserver.GateRule{}, fmt.Errorf("%w: the rule %s uses the strategy %q: update the gavel CLI", preparegate.ErrUnknownRule, published.Subtype, strategy.Type)
	}
	return rule, nil
}

func missingPayload(published gavelapi.ProjectRuleView) error {
	return fmt.Errorf("%w: the rule %s of strategy %s carries no thresholds: update the server, or judge without --server", preparegate.ErrGateNotPublished, published.Subtype, published.Strategy.Type)
}
