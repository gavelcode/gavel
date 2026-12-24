package finalize

import (
	"context"
	"fmt"
	"time"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/shared/application/event"
)

func (h *Handler) decide(ctx context.Context, run *finalization, circumstance circumstances.Circumstances) (ruling, error) {
	result, compared, err := run.caseFile.Judge(run.policy.Gate(), circumstance, time.Now().UTC())
	if err != nil {
		return ruling{}, fmt.Errorf("judge: execute judge: %w", err)
	}
	return h.save(ctx, &run.caseFile, result, compared)
}

func (h *Handler) save(ctx context.Context, caseFile *casefileagg.CaseFile, judged verdict.Result, compared *comparison.Comparison) (ruling, error) {
	events := event.EventsFromDomain(caseFile.Events())
	caseFile.ClearEvents()
	if err := h.caseFiles.Save(ctx, *caseFile); err != nil {
		return ruling{}, fmt.Errorf("judge: save case file: %w", err)
	}
	if err := h.caseFiles.ReplaceEarlierRuns(ctx, *caseFile); err != nil {
		h.log.WarnContext(ctx, "earlier runs of the commit were not replaced", "caseFileID", caseFile.ID().String(), "error", err)
	}
	return ruling{verdict: judged, compared: compared, events: events}, nil
}

func toVerdictView(declared verdict.Result) VerdictView {
	rulings := declared.Rulings()
	out := make([]RulingView, 0, len(rulings))
	for _, judgedRuling := range rulings {
		out = append(out, RulingView{
			Subtype: judgedRuling.Subtype().String(),
			Passed:  judgedRuling.Passed(),
			Detail:  judgedRuling.Detail(),

			NotEvaluated: !judgedRuling.Evaluated(),
		})
	}
	return VerdictView{
		Outcome:     declared.Outcome().String(),
		Rulings:     out,
		EvaluatedAt: declared.EvaluatedAt(),
	}
}
