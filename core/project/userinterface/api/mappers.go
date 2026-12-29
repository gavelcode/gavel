package api

import (
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	"github.com/usegavel/gavel/core/platform/wire"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
)

func projectFromSummary(summary projectlist.ProjectSummary) gen.Project {
	return gen.Project{
		Id:             httpx.ParseUUIDOrZero(summary.ID),
		Key:            summary.Key,
		Name:           summary.Name,
		DefaultBranch:  summary.DefaultBranch,
		AnalysedBranch: nonEmptyBranch(summary.AnalysedBranch),
		LatestVerdict:  summary.LatestVerdict,
		JudgedByGate:   summary.JudgedByGate,
		TotalFindings:  findingsOf(summary.TotalFindings),
		CreatedAt:      summary.CreatedAt,
	}
}

func ProjectDetailFromView(detail *projectgetbykey.ProjectDetail) gen.ProjectDetail {
	rules := make([]gen.ProjectRuleView, 0, len(detail.QualityGateRules))
	for _, rule := range detail.QualityGateRules {
		rules = append(rules, ruleViewOf(rule))
	}
	var counts *map[string]int32
	if detail.SeverityCounts != nil {
		named := make(map[string]int32, len(detail.SeverityCounts))
		for k, v := range detail.SeverityCounts {
			named[k] = int32(v)
		}
		counts = &named
	}
	return gen.ProjectDetail{
		Id:                 httpx.ParseUUIDOrZero(detail.ID),
		Key:                detail.Key,
		Name:               detail.Name,
		DefaultBranch:      detail.DefaultBranch,
		AnalysedBranch:     nonEmptyBranch(detail.AnalysedBranch),
		LatestVerdict:      detail.LatestVerdict,
		JudgedByGate:       detail.JudgedByGate,
		TotalFindings:      findingsOf(detail.TotalFindings),
		CreatedAt:          detail.CreatedAt,
		TargetPattern:      detail.TargetPattern,
		Languages:          nonNilStrings(detail.Languages),
		QualityGateRules:   rules,
		QualityGateDecided: detail.QualityGateDecided,
		SeverityCounts:     counts,
	}
}

func ruleViewOf(rule projectgetbykey.QualityGateRuleView) gen.ProjectRuleView {
	var minResolved *int32
	if rule.MinResolved != nil {
		resolved := int32(*rule.MinResolved)
		minResolved = &resolved
	}
	return gen.ProjectRuleView{
		Subtype:      rule.Subtype,
		StrategyType: rule.StrategyType,
		Strategy:     strategyView(rule),
		MinDelta:     rule.MinDelta,
		MinResolved:  minResolved,
	}
}

func strategyView(rule projectgetbykey.QualityGateRuleView) gen.QualityGateStrategy {
	strategy := gen.QualityGateStrategy{
		Type:               gen.QualityGateStrategyType(rule.StrategyType),
		CountBySeverity:    nil,
		ForbiddenList:      nil,
		MaxViolations:      nil,
		MinNewCodeCoverage: nil,
		MinPercentage:      nil,
	}
	switch rule.StrategyType {
	case getpolicy.StrategyCountBySeverity:
		strategy.CountBySeverity = &gen.CountBySeverityStrategy{
			MaxError:   wire.Of(int32(rule.Thresholds[getpolicy.ThresholdMaxError])),
			MaxWarning: wire.Of(int32(rule.Thresholds[getpolicy.ThresholdMaxWarning])),
			MaxNote:    wire.Of(int32(rule.Thresholds[getpolicy.ThresholdMaxNote])),
		}
	case getpolicy.StrategyMinPercentage:
		strategy.MinPercentage = &gen.MinPercentageStrategy{Min: wire.Of(rule.Thresholds[getpolicy.ThresholdMin])}
	case getpolicy.StrategyForbiddenList:
		strategy.ForbiddenList = &gen.ForbiddenListStrategy{Forbidden: nonNilStrings(rule.Forbidden)}
	case getpolicy.StrategyMaxViolations:
		strategy.MaxViolations = &gen.MaxViolationsStrategy{Max: wire.Of(int32(rule.Thresholds[getpolicy.ThresholdMax]))}
	case getpolicy.StrategyMinNewCodeCoverage:
		strategy.MinNewCodeCoverage = &gen.MinNewCodeCoverageStrategy{Min: wire.Of(rule.Thresholds[getpolicy.ThresholdMin])}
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
			MaxError:   sentCount(strategy.CountBySeverity.MaxError),
			MaxWarning: sentCount(strategy.CountBySeverity.MaxWarning),
			MaxNote:    sentCount(strategy.CountBySeverity.MaxNote),
		}
	}
	if strategy.MinPercentage != nil {
		out.MinPercentage = &gateinput.MinPercentage{Min: sentNumber(strategy.MinPercentage.Min)}
	}
	if strategy.ForbiddenList != nil {
		out.ForbiddenList = &gateinput.ForbiddenList{Forbidden: strategy.ForbiddenList.Forbidden}
	}
	if strategy.MaxViolations != nil {
		out.MaxViolations = &gateinput.MaxViolations{Max: sentCount(strategy.MaxViolations.Max)}
	}
	if strategy.MinNewCodeCoverage != nil {
		out.MinNewCodeCoverage = &gateinput.MinNewCodeCoverage{Min: sentNumber(strategy.MinNewCodeCoverage.Min)}
	}
	return out
}

func sentNumber(field wire.Required[float64]) *float64 {
	value, sent := field.Get()
	if !sent {
		return nil
	}
	return &value
}

func sentCount(field wire.Required[int32]) *int {
	value, sent := field.Get()
	if !sent {
		return nil
	}
	count := int(value)
	return &count
}

func findingsOf(count *int) *int32 {
	if count == nil {
		return nil
	}
	narrowed := int32(*count)
	return &narrowed
}

func nonEmptyBranch(branch string) *string {
	if branch == "" {
		return nil
	}
	return &branch
}
