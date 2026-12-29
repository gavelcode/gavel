package gavelserver

import (
	"context"
	"fmt"
	"net/http"

	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	gavelapi "github.com/usegavel/gavel/core/platform/infrastructure/gavelapi/gen"
	"github.com/usegavel/gavel/core/platform/wire"
)

func (c *Client) PublishedGate(ctx context.Context, projectKey string) (sendtoserver.Gate, error) {
	resp, err := c.api.GetProjectWithResponse(ctx, gavelapi.ProjectKey(projectKey))
	if err != nil {
		return sendtoserver.Gate{}, fmt.Errorf("request: %w", err)
	}
	missing, err := notThere(resp.StatusCode(), resp.HTTPResponse, resp.JSON404)
	if err != nil {
		return sendtoserver.Gate{}, fmt.Errorf("read the gate of %s: %w", projectKey, err)
	}
	if missing {
		return sendtoserver.Gate{}, fmt.Errorf("project %s: status 404: %w", projectKey, preparegate.ErrProjectNotOnServer)
	}
	if resp.JSON200 == nil {
		if status := resp.StatusCode(); status == http.StatusUnauthorized || status == http.StatusForbidden {
			return sendtoserver.Gate{}, fmt.Errorf("read the gate of %s: %w", projectKey, c.refusal(status, resp.Body, sendtoserver.ErrForbidden))
		}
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
	return sendtoserver.Gate{Rules: rules, Decided: resp.JSON200.QualityGateDecided || len(rules) > 0}, nil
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
		limits, err := thresholdsOf(published,
			countLimit("maxError", strategy.CountBySeverity.MaxError),
			countLimit("maxWarning", strategy.CountBySeverity.MaxWarning),
			countLimit("maxNote", strategy.CountBySeverity.MaxNote),
		)
		if err != nil {
			return sendtoserver.GateRule{}, err
		}
		rule.Thresholds = limits
	case gavelapi.MinPercentage:
		if strategy.MinPercentage == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		limits, err := thresholdsOf(published, percentLimit("min", strategy.MinPercentage.Min))
		if err != nil {
			return sendtoserver.GateRule{}, err
		}
		rule.Thresholds = limits
	case gavelapi.ForbiddenList:
		if strategy.ForbiddenList == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		rule.Forbidden = append([]string{}, strategy.ForbiddenList.Forbidden...)
	case gavelapi.MaxViolations:
		if strategy.MaxViolations == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		limits, err := thresholdsOf(published, countLimit("max", strategy.MaxViolations.Max))
		if err != nil {
			return sendtoserver.GateRule{}, err
		}
		rule.Thresholds = limits
	case gavelapi.MinNewCodeCoverage:
		if strategy.MinNewCodeCoverage == nil {
			return sendtoserver.GateRule{}, missingPayload(published)
		}
		limits, err := thresholdsOf(published, percentLimit("min", strategy.MinNewCodeCoverage.Min))
		if err != nil {
			return sendtoserver.GateRule{}, err
		}
		rule.Thresholds = limits
	default:
		return sendtoserver.GateRule{}, fmt.Errorf("%w: the rule %s uses the strategy %q: update the gavel CLI", preparegate.ErrUnknownRule, published.Subtype, strategy.Type)
	}
	return rule, nil
}

func missingPayload(published gavelapi.ProjectRuleView) error {
	return fmt.Errorf("%w: the rule %s of strategy %s carries no thresholds: update the server, or judge without --server", preparegate.ErrGateNotPublished, published.Subtype, published.Strategy.Type)
}

type limit struct {
	name  string
	value float64
	sent  bool
}

func countLimit(name string, field wire.Required[int32]) limit {
	value, sent := field.Get()
	return limit{name: name, value: float64(value), sent: sent}
}

func percentLimit(name string, field wire.Required[float64]) limit {
	value, sent := field.Get()
	return limit{name: name, value: value, sent: sent}
}

func thresholdsOf(published gavelapi.ProjectRuleView, limits ...limit) (map[string]float64, error) {
	thresholds := make(map[string]float64, len(limits))
	for _, given := range limits {
		if !given.sent {
			return nil, fmt.Errorf("%w: the rule %s of strategy %s carries no %s: update the server, or judge without --server", preparegate.ErrGateNotPublished, published.Subtype, published.Strategy.Type, given.name)
		}
		thresholds[given.name] = given.value
	}
	return thresholds, nil
}
