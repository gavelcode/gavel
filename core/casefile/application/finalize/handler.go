package finalize

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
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
	classify    *classify.Handler
	judge       *judge.Handler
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
	classifyH *classify.Handler,
	judgeH *judge.Handler,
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
	if classifyH == nil {
		panic("finalize: classify handler must not be nil")
	}
	if judgeH == nil {
		panic("finalize: judge handler must not be nil")
	}
	handler := &Handler{
		caseFiles:   caseFiles,
		policies:    policies,
		baselines:   baselines,
		classify:    classifyH,
		judge:       judgeH,
		deltaWriter: deltaWriter,
		log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, opt := range opts {
		opt(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	tenantID, err := tenant.ParseTenantID(cmd.TenantID())
	if err != nil {
		return Result{}, fmt.Errorf("tenant id: %w", err)
	}
	cfID, err := casefilevo.ParseCaseFileID(cmd.CaseFileID())
	if err != nil {
		return Result{}, fmt.Errorf("case file id: %w", err)
	}
	caseFile, err := h.caseFiles.FindByID(ctx, tenantID, cfID)
	if err != nil {
		return Result{}, fmt.Errorf("load case file: %w", err)
	}

	policy, err := h.policies.ForProject(ctx, caseFile.TenantID(), caseFile.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("load project policy: %w", err)
	}
	defaultBranch := policy.DefaultBranch()
	branch, err := casefilevo.NewBranch(caseFile.Branch())
	if err != nil {
		return Result{}, fmt.Errorf("case file branch: %w", err)
	}

	findings := extractFindings(caseFile.Evidences())

	fingerprints := cmd.Fingerprints()
	if fingerprints == nil {
		fingerprints = extractFingerprintStrings(findings)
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

	coveragePercent := extractCoveragePercent(caseFile.Evidences())
	coverageMeasured := cmd.UnmeasuredCoverage() == nil && (hasCoverageEvidence(caseFile.Evidences()) || len(cmd.FileCoverage()) > 0)

	var reference referenceBaseline
	var delta Delta
	if !cmd.Absolute() {
		reference, err = h.loadReference(ctx, caseFile.TenantID(), caseFile.ProjectID(), branch, defaultBranch)
		if err != nil {
			return Result{}, err
		}
		delta = reference.deltaOf(fingerprints, cmd.ArchDelta())
	}

	var verdictView judge.VerdictView
	var events []event.Event
	var trackingPtr *evidencedto.Tracking

	if precomputed := cmd.PrecomputedVerdict(); precomputed != nil {
		vv, evts, err := h.recordPrecomputedVerdict(ctx, &caseFile, precomputed)
		if err != nil {
			return Result{}, err
		}
		verdictView = vv
		events = evts
	} else {
		if !cmd.Absolute() && !caseFile.IsFreshEvaluation() {
			classifyCmd, err := classify.NewCommand(cmd.TenantID(), caseFile.ProjectID().String(), defaultBranch.String(), findings)
			if err != nil {
				return Result{}, fmt.Errorf("classify command: %w", err)
			}
			classifyRes, err := h.classify.Execute(ctx, classifyCmd)
			if err != nil {
				return Result{}, fmt.Errorf("classify: %w", err)
			}
			t := classifyRes.Tracking
			trackingPtr = &t
		}

		var judgeOpts []judge.CommandOption
		if reason := cmd.UnmeasuredCoverage(); reason != nil {
			judgeOpts = append(judgeOpts, judge.WithUnmeasuredCoverage(*reason))
		}
		if reason := cmd.UnmeasuredNewCode(); reason != nil {
			judgeOpts = append(judgeOpts, judge.WithUnmeasuredNewCode(*reason))
		}
		if result := cmd.TestResult(); result != nil {
			judgeOpts = append(judgeOpts, judge.WithTestResult(*result))
		}
		if !cmd.Absolute() {
			baselineDelta := buildBaselineDelta(delta, coveragePercent, coverageMeasured)
			judgeOpts = append(judgeOpts, judge.WithBaselineDelta(&baselineDelta))
		}

		judgeCmd, err := judge.NewCommand(cmd.TenantID(), caseFile.ID().String(), trackingPtr, judgeOpts...)
		if err != nil {
			return Result{}, fmt.Errorf("judge command: %w", err)
		}
		judgeRes, err := h.judge.Execute(ctx, judgeCmd)
		if err != nil {
			return Result{}, fmt.Errorf("judge: %w", err)
		}
		verdictView = judgeRes.Verdict
		events = judgeRes.Events
	}

	baselineCreated := false
	if !cmd.Absolute() && !cmd.NoBaselineUpdate() {
		current := h.currentStanding(ctx, fingerprints, archViolations, cmd.Quick(), coverageMeasured, coveragePercent, cmd.FileCoverage())
		judged, err := domainVerdict(verdictView)
		if err != nil {
			h.log.WarnContext(ctx, "baseline not updated", "error", err)
		} else {
			seeded := h.recordBaseline(ctx, caseFile.TenantID(), caseFile.ProjectID(), branch, defaultBranch, judged, current, reference)
			baselineCreated = seeded && !delta.HasPrevious
		}
	}

	counters := buildCounters(caseFile.Evidences(), fingerprints, trackingPtr, delta)
	h.writeDelta(ctx, caseFile.ID().String(), counters, newFingerprintsOf(trackingPtr, delta))

	return Result{
		CaseFileID: caseFile.ID().String(),
		Verdict:    verdictView,
		Counters:   counters,
		Delta:      delta,
		Events:     events,

		BaselineCreated: baselineCreated,
	}, nil
}

func domainVerdict(view judge.VerdictView) (verdict.Result, error) {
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

func (h *Handler) recordPrecomputedVerdict(ctx context.Context, caseFile *casefileagg.CaseFile, precomputed *PrecomputedVerdict) (judge.VerdictView, []event.Event, error) {
	rulingViews := make([]judge.RulingView, 0, len(precomputed.Rulings))
	for _, r := range precomputed.Rulings {
		rulingViews = append(rulingViews, judge.RulingView{
			Subtype: r.Subtype,
			Passed:  r.Passed,
			Detail:  r.Detail,
		})
	}
	view := judge.VerdictView{
		Outcome:     precomputed.Outcome,
		Rulings:     rulingViews,
		EvaluatedAt: precomputed.EvaluatedAt,
	}

	v, err := domainVerdict(view)
	if err != nil {
		return judge.VerdictView{}, nil, err
	}

	if err := caseFile.RecordVerdict(v); err != nil {
		return judge.VerdictView{}, nil, fmt.Errorf("record verdict: %w", err)
	}

	events := event.EventsFromDomain(caseFile.Events())
	caseFile.ClearEvents()

	if err := h.caseFiles.Save(ctx, *caseFile); err != nil {
		return judge.VerdictView{}, nil, fmt.Errorf("save case file: %w", err)
	}

	return view, events, nil
}

func (h *Handler) writeDelta(ctx context.Context, caseFileID string, counters Counters, newFingerprints map[string]bool) {
	if h.deltaWriter == nil {
		return
	}
	if err := h.deltaWriter.WriteDelta(ctx, caseFileID, counters, newFingerprints); err != nil {
		h.log.Warn("failed to write delta", "caseFileID", caseFileID, "error", err)
	}
}

func newFingerprintsOf(tracking *evidencedto.Tracking, delta Delta) map[string]bool {
	if tracking != nil {
		fingerprints := make(map[string]bool, len(tracking.NewFindings))
		for _, f := range tracking.NewFindings {
			fingerprints[f.FingerprintID] = true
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

func buildBaselineDelta(delta Delta, coveragePercent float64, coverageMeasured bool) casefilevo.BaselineDelta {
	var previousCoverage *float64
	if delta.PreviousCoveragePercent != nil && coverageMeasured {
		previousCoverage = delta.PreviousCoveragePercent
	}
	return casefilevo.NewBaselineDelta(delta.FixedCount, delta.FixedViolationsCount, previousCoverage, coveragePercent)
}

func extractFindings(evidences []evidence.Evidence) []finding.Finding {
	var all []finding.Finding
	for _, ev := range evidences {
		fc, ok := ev.Content().(finding.Content)
		if !ok {
			continue
		}
		all = append(all, fc.Findings()...)
	}
	return all
}

const percentageMultiplier = 100

func hasCoverageEvidence(evidences []evidence.Evidence) bool {
	for _, ev := range evidences {
		if _, ok := ev.Content().(coverage.Content); ok {
			return true
		}
	}
	return false
}

func extractCoveragePercent(evidences []evidence.Evidence) float64 {
	for _, ev := range evidences {
		c, ok := ev.Content().(coverage.Content)
		if ok && c.TotalLines() > 0 {
			return float64(c.CoveredLines()) / float64(c.TotalLines()) * percentageMultiplier
		}
	}
	return 0
}

func extractFingerprintStrings(findings []finding.Finding) []string {
	if len(findings) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(findings))
	fps := make([]string, 0, len(findings))
	for _, f := range findings {
		v := f.ID().Value()
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		fps = append(fps, v)
	}
	return fps
}

func extractArchIDStrings(evidences []evidence.Evidence) ([]string, bool) {
	for _, ev := range evidences {
		ac, ok := ev.Content().(architecture.Content)
		if !ok {
			continue
		}
		ids := make([]string, 0, len(ac.Violations()))
		for _, v := range ac.Violations() {
			ids = append(ids, v.Rule()+":"+v.SourcePkg()+":"+v.TargetPkg())
		}
		return ids, true
	}
	return nil, false
}

func buildCounters(evidences []evidence.Evidence, fingerprints []string, tracking *evidencedto.Tracking, delta Delta) Counters {
	out := Counters{
		FindingsCount:   len(fingerprints),
		CoveragePercent: extractCoveragePercent(evidences),
	}
	if tracking != nil {
		out.HasTracking = true
		out.NewCount = len(tracking.NewFindings)
		out.ExistingCount = len(tracking.ExistingFindings)
		out.ResolvedCount = tracking.ResolvedCount
	} else if delta.HasPrevious {
		out.HasTracking = true
		out.NewCount = delta.NewCount
		out.ExistingCount = delta.ExistingCount
		out.ResolvedCount = delta.FixedCount
	}
	return out
}
