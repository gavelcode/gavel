package judge

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type Handler struct {
	caseFiles casefilerepo.CaseFileRepository
	policies  services.JudgingPolicies
}

func NewHandler(caseFiles casefilerepo.CaseFileRepository, policies services.JudgingPolicies) *Handler {
	if caseFiles == nil {
		panic("judge: caseFiles repository must not be nil")
	}
	if policies == nil {
		panic("judge: judging policies must not be nil")
	}
	return &Handler{caseFiles: caseFiles, policies: policies}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}

	caseFileID, err := casefilevo.ParseCaseFileID(cmd.CaseFileID())
	if err != nil {
		return Result{}, fmt.Errorf("reconstitute case file ID: %w", err)
	}

	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, caseFileID)
	if err != nil {
		return Result{}, fmt.Errorf("load case file: %w", err)
	}

	policy, err := h.policies.ForProject(ctx, caseFile.TenantID(), caseFile.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("load judging policy: %w", err)
	}

	var domainTracking *tracking.Result
	if cmd.Tracking() != nil {
		t, err := evidencedto.TrackingToDomain(*cmd.Tracking())
		if err != nil {
			return Result{}, fmt.Errorf("tracking: %w", err)
		}
		domainTracking = &t
	}

	var judgeOpts []casefileagg.JudgeOption
	if reason := cmd.UnmeasuredCoverage(); reason != nil {
		judgeOpts = append(judgeOpts, casefileagg.WithUnmeasuredCoverage(*reason))
	}
	if reason := cmd.UnmeasuredNewCode(); reason != nil {
		judgeOpts = append(judgeOpts, casefileagg.WithUnmeasuredNewCode(*reason))
	}
	if result := cmd.TestResult(); result != nil {
		judgeOpts = append(judgeOpts, casefileagg.WithTestResult(*result))
	}
	verdictResult, err := caseFile.Judge(policy.Gate(), domainTracking, time.Now().UTC(), cmd.BaselineDelta(), judgeOpts...)
	if err != nil {
		return Result{}, fmt.Errorf("execute judge: %w", err)
	}

	events := caseFile.Events()
	caseFile.ClearEvents()

	if err := h.caseFiles.Save(ctx, caseFile); err != nil {
		return Result{}, fmt.Errorf("save case file: %w", err)
	}

	return Result{
		CaseFileID: cmd.CaseFileID(),
		Verdict:    toVerdictView(verdictResult),
		Events:     event.EventsFromDomain(events),
	}, nil
}

func toVerdictView(verdictResult verdict.Result) VerdictView {
	rulings := verdictResult.Rulings()
	out := make([]RulingView, 0, len(rulings))
	for _, r := range rulings {
		out = append(out, RulingView{
			Subtype: r.Subtype().String(),
			Passed:  r.Passed(),
			Detail:  r.Detail(),
		})
	}
	return VerdictView{
		Outcome:     verdictResult.Outcome().String(),
		Rulings:     out,
		EvaluatedAt: verdictResult.EvaluatedAt(),
	}
}
