package finalize

import (
	"context"
	"fmt"
	"time"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/shared/application/event"
)

func (h *Handler) decide(ctx context.Context, run *finalization, cmd Command, measured measurements, reference referenceBaseline, delta Delta, absolute bool) (ruling, error) {
	var classified *tracking.Result
	if !absolute {
		result := reference.classify(extractFindings(run.caseFile.Evidences()))
		classified = &result
	}
	result, err := run.caseFile.Judge(
		run.policy.Gate(),
		classified,
		time.Now().UTC(),
		baselineDeltaOf(absolute, delta, measured),
		judgeOptions(cmd, reference, measured, absolute)...,
	)
	if err != nil {
		return ruling{}, fmt.Errorf("judge: execute judge: %w", err)
	}
	return h.save(ctx, &run.caseFile, result, classified, "judge: save case file")
}

func baselineDeltaOf(absolute bool, delta Delta, measured measurements) *casefilevo.BaselineDelta {
	if absolute {
		return nil
	}
	var previousCoverage *float64
	if delta.PreviousCoveragePercent != nil && measured.coverageMeasured {
		previousCoverage = delta.PreviousCoveragePercent
	}
	baselineDelta := casefilevo.NewBaselineDelta(delta.FixedCount, delta.FixedViolationsCount, previousCoverage, measured.coveragePercent)
	return &baselineDelta
}

func judgeOptions(cmd Command, reference referenceBaseline, measured measurements, absolute bool) []casefileagg.JudgeOption {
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
	if !absolute && measured.archEvaluated {
		options = append(options, casefileagg.WithViolationTracking(reference.compareViolations(measured.archIDs)))
	}
	if cmd.SubmittedEvidenceRequired() {
		options = append(options, casefileagg.WithRequiredEvidence(evidence.SubtypeLicense, evidence.SubtypeCoverage))
	}
	return options
}

func (h *Handler) save(ctx context.Context, caseFile *casefileagg.CaseFile, judged verdict.Result, classified *tracking.Result, failure string) (ruling, error) {
	events := event.EventsFromDomain(caseFile.Events())
	caseFile.ClearEvents()
	if err := h.caseFiles.Save(ctx, *caseFile); err != nil {
		return ruling{}, fmt.Errorf("%s: %w", failure, err)
	}
	return ruling{verdict: judged, events: events, tracking: classified}, nil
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
