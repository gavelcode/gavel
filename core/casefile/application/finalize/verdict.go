package finalize

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/shared/application/event"
)

func (h *Handler) decide(ctx context.Context, run *finalization, cmd Command, measured measurements, delta Delta) (ruling, error) {
	if precomputed := cmd.PrecomputedVerdict(); precomputed != nil {
		return h.recordPrecomputedVerdict(ctx, &run.caseFile, precomputed)
	}
	classified, err := h.classify(ctx, run, cmd)
	if err != nil {
		return ruling{}, err
	}
	result, err := run.caseFile.Judge(
		run.policy.Gate(),
		classified,
		time.Now().UTC(),
		baselineDeltaOf(cmd, delta, measured),
		judgeOptions(cmd)...,
	)
	if err != nil {
		return ruling{}, fmt.Errorf("judge: execute judge: %w", err)
	}
	return h.save(ctx, &run.caseFile, toVerdictView(result), classified, "judge: save case file")
}

func (h *Handler) classify(ctx context.Context, run *finalization, cmd Command) (*tracking.Result, error) {
	if cmd.Absolute() || run.caseFile.IsFreshEvaluation() {
		return nil, nil
	}
	known := baseline.Baseline{}
	stored, err := h.baselines.FindByBranch(ctx, run.caseFile.TenantID(), run.caseFile.ProjectID(), run.defaultBranch)
	switch {
	case errors.Is(err, baseline.ErrBaselineNotFound):
	case err != nil:
		return nil, fmt.Errorf("classify: load previous fingerprints: %w", err)
	default:
		known = stored
	}
	classified := known.Classify(extractFindings(run.caseFile.Evidences()))
	return &classified, nil
}

func baselineDeltaOf(cmd Command, delta Delta, measured measurements) *casefilevo.BaselineDelta {
	if cmd.Absolute() {
		return nil
	}
	var previousCoverage *float64
	if delta.PreviousCoveragePercent != nil && measured.coverageMeasured {
		previousCoverage = delta.PreviousCoveragePercent
	}
	baselineDelta := casefilevo.NewBaselineDelta(delta.FixedCount, delta.FixedViolationsCount, previousCoverage, measured.coveragePercent)
	return &baselineDelta
}

func judgeOptions(cmd Command) []casefileagg.JudgeOption {
	var options []casefileagg.JudgeOption
	if reason := cmd.UnmeasuredCoverage(); reason != nil {
		options = append(options, casefileagg.WithUnmeasuredCoverage(*reason))
	}
	if reason := cmd.UnmeasuredNewCode(); reason != nil {
		options = append(options, casefileagg.WithUnmeasuredNewCode(*reason))
	}
	if result := cmd.TestResult(); result != nil {
		options = append(options, casefileagg.WithTestResult(*result))
	}
	return options
}

func (h *Handler) recordPrecomputedVerdict(ctx context.Context, caseFile *casefileagg.CaseFile, precomputed *PrecomputedVerdict) (ruling, error) {
	rulingViews := make([]RulingView, 0, len(precomputed.Rulings))
	for _, r := range precomputed.Rulings {
		rulingViews = append(rulingViews, RulingView{
			Subtype: r.Subtype,
			Passed:  r.Passed,
			Detail:  r.Detail,
		})
	}
	view := VerdictView{
		Outcome:     precomputed.Outcome,
		Rulings:     rulingViews,
		EvaluatedAt: precomputed.EvaluatedAt,
	}

	declared, err := domainVerdict(view)
	if err != nil {
		return ruling{}, err
	}
	if err := caseFile.RecordVerdict(declared); err != nil {
		return ruling{}, fmt.Errorf("record verdict: %w", err)
	}
	return h.save(ctx, caseFile, view, nil, "save case file")
}

func (h *Handler) save(ctx context.Context, caseFile *casefileagg.CaseFile, view VerdictView, classified *tracking.Result, failure string) (ruling, error) {
	events := event.EventsFromDomain(caseFile.Events())
	caseFile.ClearEvents()
	if err := h.caseFiles.Save(ctx, *caseFile); err != nil {
		return ruling{}, fmt.Errorf("%s: %w", failure, err)
	}
	return ruling{verdict: view, events: events, tracking: classified}, nil
}

func domainVerdict(view VerdictView) (verdict.Result, error) {
	outcome, err := verdict.NewOutcome(view.Outcome)
	if err != nil {
		return verdict.Result{}, fmt.Errorf("verdict outcome: %w", err)
	}
	rulings := make([]verdict.Ruling, 0, len(view.Rulings))
	for _, r := range view.Rulings {
		subtype, err := evidence.NewSubtype(r.Subtype)
		if err != nil {
			return verdict.Result{}, fmt.Errorf("ruling subtype: %w", err)
		}
		rulings = append(rulings, verdict.NewRuling(subtype, r.Passed, r.Detail))
	}
	result, err := verdict.Declare(outcome, rulings, view.EvaluatedAt)
	if err != nil {
		return verdict.Result{}, fmt.Errorf("declare verdict: %w", err)
	}
	return result, nil
}

func toVerdictView(declared verdict.Result) VerdictView {
	rulings := declared.Rulings()
	out := make([]RulingView, 0, len(rulings))
	for _, r := range rulings {
		out = append(out, RulingView{
			Subtype: r.Subtype().String(),
			Passed:  r.Passed(),
			Detail:  r.Detail(),
		})
	}
	return VerdictView{
		Outcome:     declared.Outcome().String(),
		Rulings:     out,
		EvaluatedAt: declared.EvaluatedAt(),
	}
}
