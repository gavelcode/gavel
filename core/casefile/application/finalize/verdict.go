package finalize

import (
	"context"
	"fmt"
	"time"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/shared/application/event"
)

func (h *Handler) decide(ctx context.Context, run *finalization, cmd Command, reference referenceBaseline, absolute bool) (ruling, error) {
	var classified *tracking.Result
	circumstance := cmd.circumstances()
	if !absolute {
		compared, err := run.caseFile.ComparedWith(reference.standing())
		if err != nil {
			return ruling{}, fmt.Errorf("judge: compare with the baseline: %w", err)
		}
		findings := compared.Findings()
		classified = &findings
		circumstance = circumstance.ComparedWith(reference.standing())
	}
	result, err := run.caseFile.Judge(run.policy.Gate(), circumstance, time.Now().UTC())
	if err != nil {
		return ruling{}, fmt.Errorf("judge: execute judge: %w", err)
	}
	return h.save(ctx, &run.caseFile, result, classified, "judge: save case file")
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
