package api

import (
	"slices"

	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	casefilegetbaseline "github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/runscope"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

func stateOf(state string) *string { return nonEmpty(state) }

func caseFileFromSummary(summary casefilelist.CaseFileSummary) gen.CaseFile {
	return gen.CaseFile{
		Id:               httpx.ParseUUIDOrZero(summary.ID),
		ProjectId:        httpx.ParseUUIDOrZero(summary.ProjectID),
		ProjectKey:       summary.ProjectKey,
		CommitSha:        summary.CommitSHA,
		Branch:           summary.Branch,
		StartedAt:        summary.StartedAt,
		VerdictOutcome:   summary.VerdictOutcome,
		TotalFindings:    findingsOf(summary.TotalFindings),
		NewFindings:      int32(summary.NewFindings),
		ExistingFindings: int32(summary.ExistingFindings),
		ResolvedFindings: int32(summary.ResolvedFindings),
		CreatedAt:        summary.CreatedAt,
		Absolute:         summary.Absolute,
		Incomplete:       summary.Incomplete,
		JudgedByGate:     summary.JudgedByGate,
		CoveragePercent:  copiedPercent(summary.CoveragePercent),
		Scope:            runScopeOf(summary.Scope),
	}
}

func copiedPercent(percent *float64) *float64 {
	if percent == nil {
		return nil
	}
	copied := *percent
	return &copied
}

func caseFileDetailFrom(src *casefileget.CaseFileDetail) gen.CaseFileDetail {
	evidences := make([]gen.Evidence, 0, len(src.Evidences))
	for _, e := range src.Evidences {
		evidences = append(evidences, gen.Evidence{
			Id:          httpx.ParseUUIDOrZero(e.ID),
			Subtype:     e.Subtype,
			Source:      e.Source,
			CollectedAt: e.CollectedAt,
		})
	}
	rulings := make([]gen.Ruling, 0, len(src.Rulings))
	for _, r := range src.Rulings {
		rulings = append(rulings, gen.Ruling{
			Subtype: r.Subtype, Passed: r.Passed, Detail: r.Detail, State: stateOf(r.State), FailedForWhatIsNew: nil, Conditions: rulingConditionsOf(r.Conditions),
		})
	}
	return gen.CaseFileDetail{
		Id:               httpx.ParseUUIDOrZero(src.ID),
		ProjectId:        httpx.ParseUUIDOrZero(src.ProjectID),
		ProjectKey:       src.ProjectKey,
		CommitSha:        src.CommitSHA,
		Branch:           src.Branch,
		StartedAt:        src.StartedAt,
		VerdictOutcome:   src.VerdictOutcome,
		TotalFindings:    findingsOf(src.TotalFindings),
		NewFindings:      int32(src.NewFindings),
		ExistingFindings: int32(src.ExistingFindings),
		ResolvedFindings: int32(src.ResolvedFindings),
		CreatedAt:        src.CreatedAt,
		Absolute:         src.Absolute,
		Incomplete:       src.Incomplete,
		JudgedByGate:     src.JudgedByGate,
		Evidences:        evidences,
		Rulings:          rulings,
		CoveragePercent:  copiedPercent(src.CoveragePercent),
		Scope:            runScopeOf(src.Scope),
	}
}

func runScopeOf(scope *runscope.Scope) *gen.RunScope {
	if scope == nil {
		return nil
	}
	excludes := slices.Clone(scope.Excludes)
	if excludes == nil {
		excludes = []string{}
	}
	return &gen.RunScope{Pattern: scope.Pattern, Excludes: &excludes}
}

func findingFromView(view findinglist.FindingView) gen.Finding {
	return gen.Finding{
		Tool:        view.Tool,
		RuleId:      view.RuleID,
		Severity:    view.Severity,
		FilePath:    view.FilePath,
		Line:        int32(view.Line),
		Message:     view.Message,
		Fingerprint: view.FingerprintID,
		Status:      view.Status,
		Source:      view.Source,
		CommitSha:   view.CommitSHA,
		Branch:      view.Branch,
		ProjectKey:  view.ProjectKey,
		CasefileId:  httpx.ParseUUIDOrZero(view.CaseFileID),
	}
}

func findingOriginsOf(origins map[string]casefilegetbaseline.Origin) *map[string]gen.FindingOrigin {
	published := make(map[string]gen.FindingOrigin, len(origins))
	for fingerprint, origin := range origins {
		published[fingerprint] = gen.FindingOrigin{Source: nonEmpty(origin.Source), File: nonEmpty(origin.Place)}
	}
	return &published
}

func violationOriginsOf(origins map[string]casefilegetbaseline.Origin) *map[string]gen.ViolationOrigin {
	published := make(map[string]gen.ViolationOrigin, len(origins))
	for id, origin := range origins {
		published[id] = gen.ViolationOrigin{Source: nonEmpty(origin.Source), Directory: nonEmpty(origin.Place)}
	}
	return &published
}

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func findingsOf(count *int) *int32 {
	if count == nil {
		return nil
	}
	narrowed := int32(*count)
	return &narrowed
}

func formerBranchesOf(branches []string) *[]string {
	if len(branches) == 0 {
		return nil
	}
	published := slices.Clone(branches)
	return &published
}

func rulingConditionsOf(conditions []latestverdicts.Condition) *[]gen.RulingCondition {
	if len(conditions) == 0 {
		return nil
	}
	published := make([]gen.RulingCondition, 0, len(conditions))
	for _, condition := range conditions {
		published = append(published, gen.RulingCondition{
			Name:     condition.Name,
			Operator: gen.RulingConditionOperator(condition.Operator),
			Measured: condition.Measured,
			Limit:    condition.Limit,
			Unit:     gen.RulingConditionUnit(condition.Unit),
			Passed:   condition.Passed,
		})
	}
	return &published
}
