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
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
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

type measurements struct {
	fingerprints     []string
	archViolations   standing.Violations
	coveragePercent  float64
	coverageMeasured bool
}

type ruling struct {
	verdict  VerdictView
	events   []event.Event
	tracking *tracking.Result
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	run, err := h.open(ctx, cmd)
	if err != nil {
		return Result{}, err
	}
	measured, err := measure(run.caseFile, cmd)
	if err != nil {
		return Result{}, err
	}

	var reference referenceBaseline
	var delta Delta
	if !cmd.Absolute() {
		reference, err = h.loadReference(ctx, run.caseFile.TenantID(), run.caseFile.ProjectID(), run.branch, run.defaultBranch)
		if err != nil {
			return Result{}, err
		}
		delta = reference.deltaOf(measured.fingerprints, cmd.ArchDelta())
	}

	decided, err := h.decide(ctx, &run, cmd, measured, delta)
	if err != nil {
		return Result{}, err
	}

	baselineCreated := h.recordBaselineOf(ctx, run, cmd, measured, decided.verdict, reference, delta)

	counters := buildCounters(measured.coveragePercent, measured.fingerprints, decided.tracking, delta)
	h.writeDelta(ctx, run.caseFile.ID().String(), counters, newFingerprintsOf(decided.tracking, delta))

	return Result{
		CaseFileID: run.caseFile.ID().String(),
		Verdict:    decided.verdict,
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

func measure(caseFile casefileagg.CaseFile, cmd Command) (measurements, error) {
	fingerprints := cmd.Fingerprints()
	if fingerprints == nil {
		fingerprints = extractFingerprintStrings(extractFindings(caseFile.Evidences()))
	}
	archIDs := cmd.ArchIDs()
	archEvaluated := archIDs != nil
	if archIDs == nil {
		archIDs, archEvaluated = extractArchIDStrings(caseFile.Evidences())
	}
	archViolations := standing.UnknownViolations()
	if archEvaluated {
		archViolations = standing.KnownViolations(archIDs)
	}

	mergedCoverage, hasCoverageEvidence, err := caseFile.Coverage()
	if err != nil {
		return measurements{}, fmt.Errorf("merge coverage: %w", err)
	}
	return measurements{
		fingerprints:     fingerprints,
		archViolations:   archViolations,
		coveragePercent:  mergedCoverage.Percent(),
		coverageMeasured: cmd.UnmeasuredCoverage() == nil && (hasCoverageEvidence || len(cmd.FileCoverage()) > 0),
	}, nil
}

func (h *Handler) recordBaselineOf(ctx context.Context, run finalization, cmd Command, measured measurements, view VerdictView, reference referenceBaseline, delta Delta) bool {
	if cmd.Absolute() || cmd.NoBaselineUpdate() {
		return false
	}
	current := h.currentStanding(ctx, measured, cmd)
	judged, err := domainVerdict(view)
	if err != nil {
		h.log.WarnContext(ctx, "baseline not updated", "error", err)
		return false
	}
	seeded := h.recordBaseline(ctx, run.caseFile.TenantID(), run.caseFile.ProjectID(), run.branch, run.defaultBranch, judged, current, reference)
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

func newFingerprintsOf(result *tracking.Result, delta Delta) map[string]bool {
	if result != nil {
		fingerprints := make(map[string]bool, len(result.NewFindings()))
		for _, f := range result.NewFindings() {
			fingerprints[f.ID().Value()] = true
		}
		return fingerprints
	}
	if delta.HasPrevious {
		if delta.NewFingerprints == nil {
			return map[string]bool{}
		}
		return delta.NewFingerprints
	}
	return nil
}

func buildCounters(coveragePercent float64, fingerprints []string, result *tracking.Result, delta Delta) Counters {
	out := Counters{
		FindingsCount:   len(fingerprints),
		CoveragePercent: coveragePercent,
	}
	if result != nil {
		out.HasTracking = true
		out.NewCount = len(result.NewFindings())
		out.ExistingCount = len(result.ExistingFindings())
		out.ResolvedCount = result.ResolvedCount()
	} else if delta.HasPrevious {
		out.HasTracking = true
		out.NewCount = delta.NewCount
		out.ExistingCount = delta.ExistingCount
		out.ResolvedCount = delta.FixedCount
	}
	return out
}
