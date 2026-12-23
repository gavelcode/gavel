package postgres

import (
	"encoding/json"
	"fmt"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type forbiddenParams struct {
	Forbidden []string `json:"forbidden"`
}

func serializeRule(rule gatepolicy.Rule) (string, string, error) {
	switch rule.Strategy() {
	case gatepolicy.StrategyZeroTolerance:
		return rule.Strategy(), "{}", nil
	case gatepolicy.StrategyForbiddenList:
		forbidden := rule.Forbidden()
		if forbidden == nil {
			forbidden = []string{}
		}
		params, err := json.Marshal(forbiddenParams{Forbidden: forbidden})
		if err != nil {
			return "", "", fmt.Errorf("marshal %s params: %w", rule.Strategy(), err)
		}
		return rule.Strategy(), string(params), nil
	}
	thresholds := rule.Thresholds()
	if len(thresholds) == 0 {
		return rule.Strategy(), "{}", nil
	}
	params, err := json.Marshal(thresholds)
	if err != nil {
		return "", "", fmt.Errorf("marshal %s params: %w", rule.Strategy(), err)
	}
	return rule.Strategy(), string(params), nil
}

func deserializeRule(subtype, strategyType, paramsJSON string, conditions ...gatepolicy.RuleOption) (gatepolicy.Rule, error) {
	params, err := strategyOptions(strategyType, paramsJSON)
	if err != nil {
		return gatepolicy.Rule{}, fmt.Errorf("unmarshal %s params: %w", strategyType, err)
	}
	rule, err := gatepolicy.NewRule(subtype, strategyType, append(params, conditions...)...)
	if err != nil {
		return gatepolicy.Rule{}, fmt.Errorf("new rule: %w", err)
	}
	return rule, nil
}

func strategyOptions(strategyType, paramsJSON string) ([]gatepolicy.RuleOption, error) {
	switch strategyType {
	case gatepolicy.StrategyZeroTolerance:
		return nil, nil
	case gatepolicy.StrategyForbiddenList:
		var params forbiddenParams
		if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
			return nil, fmt.Errorf("forbidden list: %w", err)
		}
		return []gatepolicy.RuleOption{gatepolicy.WithForbidden(params.Forbidden)}, nil
	}
	var thresholds map[string]float64
	if err := json.Unmarshal([]byte(paramsJSON), &thresholds); err != nil {
		return nil, fmt.Errorf("thresholds: %w", err)
	}
	opts := make([]gatepolicy.RuleOption, 0, len(thresholds))
	for name, value := range thresholds {
		opts = append(opts, gatepolicy.WithThreshold(name, value))
	}
	return opts, nil
}
