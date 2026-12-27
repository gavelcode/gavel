package api

import (
	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
)

func pleadingFromSummary(summary pleadinglist.PleadingSummary) gen.Pleading {
	return gen.Pleading{
		Id:           httpx.ParseUUIDOrZero(summary.ID),
		ProjectId:    httpx.ParseUUIDOrZero(summary.ProjectID),
		ProjectKey:   summary.ProjectKey,
		Number:       int32(summary.Number),
		Title:        summary.Title,
		Petitioner:   summary.Petitioner,
		SourceBranch: summary.SourceBranch,
		TargetBranch: summary.TargetBranch,
		CommitSha:    summary.CommitSHA,
		CaseFileId:   caseFileID(summary.CaseFileID),
		GateResult:   gateResultFromList(summary.GateResult),
		CreatedAt:    summary.FiledAt,
		UpdatedAt:    summary.AmendedAt,
	}
}

func pleadingFromDetail(detail *pleadingget.PleadingDetail) gen.Pleading {
	return gen.Pleading{
		Id:           httpx.ParseUUIDOrZero(detail.ID),
		ProjectId:    httpx.ParseUUIDOrZero(detail.ProjectID),
		ProjectKey:   detail.ProjectKey,
		Number:       int32(detail.Number),
		Title:        detail.Title,
		Petitioner:   detail.Petitioner,
		SourceBranch: detail.SourceBranch,
		TargetBranch: detail.TargetBranch,
		CommitSha:    detail.CommitSHA,
		CaseFileId:   caseFileID(detail.CaseFileID),
		GateResult:   gateResultFromGet(detail.GateResult),
		CreatedAt:    detail.FiledAt,
		UpdatedAt:    detail.AmendedAt,
	}
}

func caseFileID(raw string) *uuid.UUID {
	if raw == "" {
		return nil
	}
	parsed := httpx.ParseUUIDOrZero(raw)
	return &parsed
}

func gateResultFromList(gateResult *pleadinglist.GateResult) *gen.GateResult {
	if gateResult == nil {
		return nil
	}
	return &gen.GateResult{Passed: gateResult.Passed}
}

func gateResultFromGet(gateResult *pleadingget.GateResult) *gen.GateResult {
	if gateResult == nil {
		return nil
	}
	out := gen.GateResult{Passed: gateResult.Passed}
	conds := make([]gen.GateCondition, 0, len(gateResult.Conditions))
	for _, cond := range gateResult.Conditions {
		conds = append(conds, gen.GateCondition{
			Label: cond.Label, Operator: cond.Operator, Value: cond.Value, Threshold: cond.Threshold, State: cond.State,
		})
	}
	if len(conds) > 0 {
		out.Conditions = &conds
	}
	return &out
}
