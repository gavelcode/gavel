package finalize

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Handler struct {
	caseFiles casefilerepo.CaseFileRepository
	policies  services.JudgingPolicies
	baselines casefilerepo.BaselineRepository
	recorder  *recordbaseline.Handler
	log       *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(
	caseFiles casefilerepo.CaseFileRepository,
	policies services.JudgingPolicies,
	baselines casefilerepo.BaselineRepository,
	recorder *recordbaseline.Handler,
	opts ...HandlerOption,
) *Handler {
	if caseFiles == nil {
		panic("finalize: caseFiles repository must not be nil")
	}
	if policies == nil {
		panic("finalize: policies must not be nil")
	}
	if baselines == nil {
		panic("finalize: baselines repository must not be nil")
	}
	if recorder == nil {
		panic("finalize: baseline recorder must not be nil")
	}
	handler := &Handler{
		caseFiles: caseFiles,
		policies:  policies,
		baselines: baselines,
		recorder:  recorder,
		log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

type finalization struct {
	caseFile casefileagg.CaseFile
	policy   judgingpolicy.Policy
}

type ruling struct {
	verdict  verdict.Result
	compared *comparison.Comparison
	events   []event.Event
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	run, err := h.open(ctx, cmd)
	if err != nil {
		return Result{}, err
	}
	var result Result
	if stored, judged := run.caseFile.Verdict(); judged {
		result, err = h.answerAgain(ctx, run, stored, cmd)
	} else {
		result, err = h.judge(ctx, &run, cmd)
	}
	if err != nil {
		return Result{}, err
	}
	if cmd.recordsBaseline() {
		result = h.recordBaseline(ctx, cmd, result)
	}
	h.replaceEarlierRuns(ctx, run.caseFile)
	return result, nil
}

func (h *Handler) judge(ctx context.Context, run *finalization, cmd Command) (Result, error) {
	observed, err := run.caseFile.Observed()
	if err != nil {
		return Result{}, fmt.Errorf("observe case file: %w", err)
	}

	circumstance := cmd.circumstances()
	var reference standing.Standing
	if !run.caseFile.IsAbsolute() {
		reference, err = h.loadReference(ctx, run.caseFile.TenantID(), run.caseFile.ProjectID(), run.policy.ReferenceBranches())
		if err != nil {
			return Result{}, err
		}
		circumstance = circumstance.ComparedWith(reference)
	}

	decided, err := h.decide(ctx, run, circumstance)
	if err != nil {
		return Result{}, err
	}

	var delta Delta
	if decided.compared != nil {
		delta = deltaOf(*decided.compared, reference)
	}
	percent, measured := observed.Coverage().Percent()
	found, compared := run.caseFile.Changes()
	counters := buildCounters(percent, measured, observed, found, compared)

	return Result{
		CaseFileID: run.caseFile.ID().String(),
		Verdict:    toVerdictView(decided.verdict, &run.caseFile),
		Counters:   counters,
		Delta:      delta,
		Events:     decided.events,
	}, nil
}

func (h *Handler) answerAgain(ctx context.Context, run finalization, stored verdict.Result, cmd Command) (Result, error) {
	observed, err := run.caseFile.Observed()
	if err != nil {
		return Result{}, fmt.Errorf("observe case file: %w", err)
	}
	percent, measured := observed.Coverage().Percent()
	found, compared := run.caseFile.Changes()
	return Result{
		CaseFileID: run.caseFile.ID().String(),
		Verdict:    toVerdictView(stored, &run.caseFile),
		Counters:   buildCounters(percent, measured, observed, found, compared),
		Delta:      deltaFromChanges(found, compared, comparison.WhyResolvedAreUnknownOf(!stored.AnalysisCompleted(), cmd.circumstances().PartOfTheProject())),
	}, nil
}

func (h *Handler) replaceEarlierRuns(ctx context.Context, judged casefileagg.CaseFile) {
	if err := h.caseFiles.ReplaceEarlierRuns(ctx, judged); err != nil {
		h.log.WarnContext(ctx, "earlier runs of the commit were not replaced", "caseFileID", judged.ID().String(), "error", err)
	}
}

func (h *Handler) recordBaseline(ctx context.Context, cmd Command, result Result) Result {
	recordCmd, err := recordbaseline.NewCommand(cmd.TenantID().String(), result.CaseFileID, cmd.baselineOptions()...)
	if err == nil {
		var recorded recordbaseline.Result
		recorded, err = h.recorder.Execute(ctx, recordCmd)
		result.BaselineCreated = recorded.BaselineCreated
	}
	switch {
	case err == nil:
	case errors.Is(err, casefileagg.ErrCaseFileNotFound):
		h.log.InfoContext(ctx, "case file replaced by a later run before its baseline was recorded; that run records it", "caseFileID", result.CaseFileID)
	default:
		result.BaselineFailure = fmt.Errorf("%w: record the baseline of case file %s: %w", ErrBaselineNotRecorded, result.CaseFileID, err)
		h.log.WarnContext(ctx, "baseline not recorded", "caseFileID", result.CaseFileID, "error", err)
	}
	return result
}

func (h *Handler) open(ctx context.Context, cmd Command) (finalization, error) {
	tenantID := cmd.TenantID()
	cfID := cmd.CaseFileID()
	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, cfID)
	if errors.Is(err, casefileagg.ErrCaseFileNotFound) {
		return finalization{}, fmt.Errorf("load case file: it does not exist, or it was judged and then replaced by a run of the same commit and branch that started later: %w", err)
	}
	if err != nil {
		return finalization{}, fmt.Errorf("load case file: %w", err)
	}
	policy, err := h.policies.ForProject(ctx, caseFile.TenantID(), caseFile.ProjectID())
	if err != nil {
		return finalization{}, fmt.Errorf("load project policy: %w", err)
	}
	return finalization{caseFile: caseFile, policy: policy}, nil
}

func buildCounters(coveragePercent float64, measured bool, observed standing.Standing, found changes.Changes, compared bool) Counters {
	out := Counters{FindingsCount: len(observed.Fingerprints()), ViolationsCount: len(observed.ViolationIDs())}
	if measured {
		out.CoveragePercent = &coveragePercent
	}
	if compared {
		out.HasTracking = true
		out.NewCount = found.NewCount()
		out.ExistingCount = found.ExistingCount()
		out.ResolvedCount = found.ResolvedCount()
	}
	return out
}
