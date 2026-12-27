package api

import (
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
)

func projectFromSummary(summary projectlist.ProjectSummary) gen.Project {
	return gen.Project{
		Id:            httpx.ParseUUIDOrZero(summary.ID),
		Key:           summary.Key,
		Name:          summary.Name,
		DefaultBranch: summary.DefaultBranch,
		LatestVerdict: summary.LatestVerdict,
		TotalFindings: int32(summary.TotalFindings),
		CreatedAt:     summary.CreatedAt,
	}
}

func ProjectDetailFromView(detail *projectgetbykey.ProjectDetail) gen.ProjectDetail {
	rules := make([]gen.ProjectRuleView, 0, len(detail.QualityGateRules))
	for _, rule := range detail.QualityGateRules {
		rules = append(rules, ruleViewOf(rule))
	}
	counts := make(map[string]int32, len(detail.SeverityCounts))
	for k, v := range detail.SeverityCounts {
		counts[k] = int32(v)
	}
	return gen.ProjectDetail{
		Id:               httpx.ParseUUIDOrZero(detail.ID),
		Key:              detail.Key,
		Name:             detail.Name,
		DefaultBranch:    detail.DefaultBranch,
		LatestVerdict:    detail.LatestVerdict,
		TotalFindings:    int32(detail.TotalFindings),
		CreatedAt:        detail.CreatedAt,
		TargetPattern:    detail.TargetPattern,
		Languages:        nonNilStrings(detail.Languages),
		QualityGateRules: rules,
		SeverityCounts:   counts,
	}
}

func ruleViewOf(rule projectgetbykey.QualityGateRuleView) gen.ProjectRuleView {
	view := gen.ProjectRuleView{
		Subtype:      rule.Subtype,
		StrategyType: rule.StrategyType,
		Strategy:     strategyView(rule),
		MinDelta:     rule.MinDelta,
	}
	if rule.MinResolved != nil {
		resolved := int32(*rule.MinResolved)
		view.MinResolved = &resolved
	}
	return view
}

func strategyView(rule projectgetbykey.QualityGateRuleView) gen.QualityGateStrategy {
	strategy := gen.QualityGateStrategy{Type: gen.QualityGateStrategyType(rule.StrategyType)}
	switch rule.StrategyType {
	case getpolicy.StrategyCountBySeverity:
		strategy.CountBySeverity = &gen.CountBySeverityStrategy{
			MaxError:   int32(rule.Thresholds[getpolicy.ThresholdMaxError]),
			MaxWarning: int32(rule.Thresholds[getpolicy.ThresholdMaxWarning]),
			MaxNote:    int32(rule.Thresholds[getpolicy.ThresholdMaxNote]),
		}
	case getpolicy.StrategyMinPercentage:
		strategy.MinPercentage = &gen.MinPercentageStrategy{Min: rule.Thresholds[getpolicy.ThresholdMin]}
	case getpolicy.StrategyForbiddenList:
		strategy.ForbiddenList = &gen.ForbiddenListStrategy{Forbidden: nonNilStrings(rule.Forbidden)}
	case getpolicy.StrategyMaxViolations:
		strategy.MaxViolations = &gen.MaxViolationsStrategy{Max: int32(rule.Thresholds[getpolicy.ThresholdMax])}
	case getpolicy.StrategyMinNewCodeCoverage:
		strategy.MinNewCodeCoverage = &gen.MinNewCodeCoverageStrategy{Min: rule.Thresholds[getpolicy.ThresholdMin]}
	}
	return strategy
}

func nonNilStrings(strategy []string) []string {
	if strategy == nil {
		return []string{}
	}
	return strategy
}

func qualityGateInput(gate gen.QualityGate) gateinput.Input {
	rules := make([]gateinput.RuleInput, 0, len(gate.Rules))
	for _, rule := range gate.Rules {
		ruleInput := gateinput.RuleInput{
			Subtype:  rule.Subtype,
			Strategy: strategyInput(rule.Strategy),
		}
		if rule.MinResolved != nil {
			v := int(*rule.MinResolved)
			ruleInput.MinResolved = &v
		}
		if rule.MinDelta != nil {
			ruleInput.MinDelta = rule.MinDelta
		}
		rules = append(rules, ruleInput)
	}
	return gateinput.Input{Rules: rules}
}

func strategyInput(strategy gen.QualityGateStrategy) gateinput.StrategyInput {
	out := gateinput.StrategyInput{Type: string(strategy.Type)}
	if strategy.CountBySeverity != nil {
		out.CountBySeverity = &gateinput.CountBySeverity{
			MaxError:   int(strategy.CountBySeverity.MaxError),
			MaxWarning: int(strategy.CountBySeverity.MaxWarning),
			MaxNote:    int(strategy.CountBySeverity.MaxNote),
		}
	}
	if strategy.MinPercentage != nil {
		out.MinPercentage = &gateinput.MinPercentage{Min: strategy.MinPercentage.Min}
	}
	if strategy.ForbiddenList != nil {
		out.ForbiddenList = &gateinput.ForbiddenList{Forbidden: strategy.ForbiddenList.Forbidden}
	}
	if strategy.MaxViolations != nil {
		out.MaxViolations = &gateinput.MaxViolations{Max: int(strategy.MaxViolations.Max)}
	}
	if strategy.MinNewCodeCoverage != nil {
		out.MinNewCodeCoverage = &gateinput.MinNewCodeCoverage{Min: strategy.MinNewCodeCoverage.Min}
	}
	return out
}
