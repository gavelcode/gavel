package finalize

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/platform/application/event"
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
	return ruling{verdict: judged, compared: compared, events: events}, nil
}

func toVerdictView(declared verdict.Result, caseFile *casefileagg.CaseFile) VerdictView {
	rulings := declared.Rulings()
	out := make([]RulingView, 0, len(rulings))
	for _, judgedRuling := range rulings {
		out = append(out, RulingView{
			Subtype: judgedRuling.Subtype().String(),
			Passed:  judgedRuling.Passed(),
			Detail:  judgedRuling.Detail(),
			State:   judgedRuling.State().String(),

			Conditions:         conditionViewsOf(judgedRuling.Conditions()),
			FailedForWhatIsNew: caseFile.FailedForWhatIsNew(judgedRuling),
		})
	}
	return VerdictView{
		Outcome:     declared.Outcome().String(),
		Rulings:     out,
		EvaluatedAt: declared.EvaluatedAt(),
	}
}

func conditionViewsOf(conditions []verdict.Condition) []latestverdicts.Condition {
	if len(conditions) == 0 {
		return nil
	}
	views := make([]latestverdicts.Condition, 0, len(conditions))
	for _, condition := range conditions {
		views = append(views, latestverdicts.ConditionOf(condition))
	}
	return views
}
