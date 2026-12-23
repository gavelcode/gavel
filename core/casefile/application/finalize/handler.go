package finalize

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type DeltaWriter interface {
	WriteDelta(ctx context.Context, caseFileID string, counters Counters, newFingerprints map[string]bool) error
}

type Handler struct {
	caseFiles   casefilerepo.CaseFileRepository
	policies    services.JudgingPolicies
	baselines   casefilerepo.BaselineRepository
	deltaWriter DeltaWriter
	log         *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(
	caseFiles casefilerepo.CaseFileRepository,
	policies services.JudgingPolicies,
	baselines casefilerepo.BaselineRepository,
	deltaWriter DeltaWriter,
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
	handler := &Handler{
		caseFiles:   caseFiles,
		policies:    policies,
		baselines:   baselines,
		deltaWriter: deltaWriter,
		log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

type finalization struct {
	caseFile      casefileagg.CaseFile
	branch        casefilevo.Branch
	defaultBranch casefilevo.Branch
	policy        judgingpolicy.Policy
}

type ruling struct {
	verdict verdict.Result
	events  []event.Event
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	run, err := h.open(ctx, cmd)
	if err != nil {
		return Result{}, err
	}
	observed, err := run.caseFile.Observed()
	if err != nil {
		return Result{}, fmt.Errorf("observe case file: %w", err)
	}

	absolute := cmd.Absolute() || run.caseFile.IsFreshEvaluation()
	circumstance := cmd.circumstances()
	var reference standing.Standing
	var compared *comparison.Comparison
	if !absolute {
		reference, err = h.loadReference(ctx, run.caseFile.TenantID(), run.caseFile.ProjectID(), run.defaultBranch)
		if err != nil {
			return Result{}, err
		}
		circumstance = circumstance.ComparedWith(reference)
		measuredAgainst, err := run.caseFile.ComparedWith(reference)
		if err != nil {
			return Result{}, fmt.Errorf("compare with the baseline: %w", err)
		}
		compared = &measuredAgainst
	}

	decided, err := h.decide(ctx, &run, circumstance)
	if err != nil {
		return Result{}, err
	}

	var delta Delta
	if compared != nil {
		delta = deltaOf(*compared, reference)
	}
	baselineCreated := h.recordBaselineOf(ctx, run, cmd, absolute, observed, decided.verdict, reference, delta)

	percent, _ := observed.Coverage().Percent()
	counters := buildCounters(percent, len(observed.Fingerprints()), compared)
	h.writeDelta(ctx, run.caseFile.ID().String(), counters, newFingerprintsOf(compared))

	return Result{
		CaseFileID: run.caseFile.ID().String(),
		Verdict:    toVerdictView(decided.verdict),
		Counters:   counters,
		Delta:      delta,
		Events:     decided.events,

		BaselineCreated: baselineCreated,
	}, nil
}

func (h *Handler) open(ctx context.Context, cmd Command) (finalization, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return finalization{}, fmt.Errorf("tenant id: %w", err)
	}
	cfID, err := casefilevo.ParseCaseFileID(cmd.CaseFileID())
	if err != nil {
		return finalization{}, fmt.Errorf("case file id: %w", err)
	}
	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, cfID)
	if err != nil {
		return finalization{}, fmt.Errorf("load case file: %w", err)
	}
	policy, err := h.policies.ForProject(ctx, caseFile.TenantID(), caseFile.ProjectID())
	if err != nil {
		return finalization{}, fmt.Errorf("load project policy: %w", err)
	}
	branch, err := casefilevo.NewBranch(caseFile.Branch())
	if err != nil {
		return finalization{}, fmt.Errorf("case file branch: %w", err)
	}
	return finalization{caseFile: caseFile, branch: branch, defaultBranch: policy.DefaultBranch(), policy: policy}, nil
}

func (h *Handler) recordBaselineOf(ctx context.Context, run finalization, cmd Command, absolute bool, observed standing.Standing, judged verdict.Result, reference standing.Standing, delta Delta) bool {
	if absolute || cmd.NoBaselineUpdate() {
		return false
	}
	current := h.currentStanding(ctx, observed, cmd)
	seeded := h.recordBaseline(ctx, run.caseFile.TenantID(), run.caseFile.ProjectID(), run.branch, run.defaultBranch, run.caseFile.StartedAt(), judged, current, reference)
	return seeded && !delta.HasPrevious
}

func (h *Handler) writeDelta(ctx context.Context, caseFileID string, counters Counters, newFingerprints map[string]bool) {
	if h.deltaWriter == nil {
		return
	}
	if err := h.deltaWriter.WriteDelta(ctx, caseFileID, counters, newFingerprints); err != nil {
		h.log.WarnContext(ctx, "failed to write delta", "caseFileID", caseFileID, "error", err)
	}
}

func newFingerprintsOf(compared *comparison.Comparison) map[string]bool {
	if compared == nil {
		return nil
	}
	newFindings := compared.Findings().NewFindings()
	fingerprints := make(map[string]bool, len(newFindings))
	for _, f := range newFindings {
		fingerprints[f.ID().Value()] = true
	}
	return fingerprints
}

func buildCounters(coveragePercent float64, findingsCount int, compared *comparison.Comparison) Counters {
	out := Counters{
		FindingsCount:   findingsCount,
		CoveragePercent: coveragePercent,
	}
	if compared != nil {
		findings := compared.Findings()
		out.HasTracking = true
		out.NewCount = len(findings.NewFindings())
		out.ExistingCount = len(findings.ExistingFindings())
		out.ResolvedCount = findings.ResolvedCount()
	}
	return out
}
