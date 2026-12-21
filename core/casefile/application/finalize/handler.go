package finalize

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates"
	casefilerepo "github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/application/event"
)

type CounterWriter interface {
	WriteCounters(ctx context.Context, caseFileID string, counters Counters) error
}

type Handler struct {
	caseFiles     casefilerepo.CaseFileRepository
	projects      projectrepo.ProjectRepository
	classify      *classify.Handler
	judge         *judge.Handler
	counterWriter CounterWriter
	log           *slog.Logger
}

type HandlerOption func(*Handler)

func WithLogger(log *slog.Logger) HandlerOption {
	return func(h *Handler) { h.log = log }
}

func NewHandler(
	caseFiles casefilerepo.CaseFileRepository,
	projects projectrepo.ProjectRepository,
	classifyH *classify.Handler,
	judgeH *judge.Handler,
	counterWriter CounterWriter,
	opts ...HandlerOption,
) *Handler {
	if caseFiles == nil {
		panic("finalize: caseFiles repository must not be nil")
	}
	if projects == nil {
		panic("finalize: projects repository must not be nil")
	}
	if classifyH == nil {
		panic("finalize: classify handler must not be nil")
	}
	if judgeH == nil {
		panic("finalize: judge handler must not be nil")
	}
	handler := &Handler{
		caseFiles:     caseFiles,
		projects:      projects,
		classify:      classifyH,
		judge:         judgeH,
		counterWriter: counterWriter,
		log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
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

	project, err := h.projects.FindByID(ctx, caseFile.TenantID(), caseFile.ProjectID())
	if err != nil {
		return Result{}, fmt.Errorf("load project: %w", err)
	}

	findings := extractFindings(caseFile.Evidences())

	fingerprints := cmd.Fingerprints()
	if fingerprints == nil {
		fingerprints = extractFingerprintStrings(findings)
	}
	archIDs := cmd.ArchIDs()
	if archIDs == nil {
		archIDs = extractArchIDStrings(caseFile.Evidences())
	}

	coveragePercent := extractCoveragePercent(caseFile.Evidences())
	coverageMeasured := cmd.UnmeasuredCoverage() == nil && (hasCoverageEvidence(caseFile.Evidences()) || len(cmd.FileCoverage()) > 0)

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
			classifyCmd, err := classify.NewCommand(project.ID().String(), project.DefaultBranch(), findings)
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
		if result := cmd.TestResult(); result != nil {
			judgeOpts = append(judgeOpts, judge.WithTestResult(*result))
		}
		if !cmd.Absolute() {
			delta := computeDelta(project, caseFile.Branch(), fingerprints, cmd.ArchDelta())
			deltaInput := buildDeltaInput(delta, project, caseFile.Branch(), coveragePercent, coverageMeasured)
			judgeOpts = append(judgeOpts, judge.WithDeltaInput(&deltaInput))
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

	var delta Delta
	baselineCreated := false
	if !cmd.Absolute() {
		delta = computeDelta(project, caseFile.Branch(), fingerprints, cmd.ArchDelta())
		if !cmd.NoBaselineUpdate() {
			seeded := updateBaseline(ctx, h.projects, project, caseFile.Branch(), verdictView.Outcome, fingerprints, archIDs, cmd.Quick(), coverageMeasured, coveragePercent, cmd.FileCoverage(), h.log)
			baselineCreated = seeded && !delta.HasPrevious
		}
	}

	counters := buildCounters(caseFile.Evidences(), fingerprints, trackingPtr, delta)
	h.writeCounters(ctx, caseFile.ID().String(), counters)

	return Result{
		CaseFileID: caseFile.ID().String(),
		Verdict:    verdictView,
		Counters:   counters,
		Delta:      delta,
		Events:     events,

		BaselineCreated: baselineCreated,
	}, nil
}

func (h *Handler) recordPrecomputedVerdict(ctx context.Context, caseFile *casefileagg.CaseFile, precomputed *PrecomputedVerdict) (judge.VerdictView, []event.Event, error) {
	var rulings []verdict.Ruling
	for _, r := range precomputed.Rulings {
		subtype, err := evidence.NewSubtype(r.Subtype)
		if err != nil {
			return judge.VerdictView{}, nil, fmt.Errorf("ruling subtype: %w", err)
		}
		rulings = append(rulings, verdict.NewRuling(subtype, r.Passed, r.Detail))
	}

	v, err := verdict.ReconstituteResult(precomputed.Outcome, rulings, precomputed.EvaluatedAt)
	if err != nil {
		return judge.VerdictView{}, nil, fmt.Errorf("reconstitute verdict: %w", err)
	}

	if err := caseFile.RecordVerdict(v); err != nil {
		return judge.VerdictView{}, nil, fmt.Errorf("record verdict: %w", err)
	}

	events := event.EventsFromDomain(caseFile.Events())
	caseFile.ClearEvents()

	if err := h.caseFiles.Save(ctx, *caseFile); err != nil {
		return judge.VerdictView{}, nil, fmt.Errorf("save case file: %w", err)
	}

	rulingViews := make([]judge.RulingView, 0, len(precomputed.Rulings))
	for _, r := range precomputed.Rulings {
		rulingViews = append(rulingViews, judge.RulingView{
			Subtype: r.Subtype,
			Passed:  r.Passed,
			Detail:  r.Detail,
		})
	}

	return judge.VerdictView{
		Outcome:     precomputed.Outcome,
		Rulings:     rulingViews,
		EvaluatedAt: precomputed.EvaluatedAt,
	}, events, nil
}

func (h *Handler) writeCounters(ctx context.Context, caseFileID string, counters Counters) {
	if h.counterWriter == nil {
		return
	}
	if err := h.counterWriter.WriteCounters(ctx, caseFileID, counters); err != nil {
		h.log.Warn("failed to write counters", "caseFileID", caseFileID, "error", err)
	}
}

func buildDeltaInput(delta Delta, project projectagg.Project, branch string, coveragePercent float64, coverageMeasured bool) casefileagg.DeltaInput {
	deltaInput := casefileagg.DeltaInput{
		FindingsResolved: delta.FixedCount,
		ArchResolved:     delta.FixedViolationsCount,
		CurrentCoverage:  coveragePercent,
	}
	baseline := project.Baseline(branch)
	if cp := baseline.CoveragePercent(); cp != nil && coverageMeasured {
		deltaInput.PreviousCoverage = cp
	}
	return deltaInput
}

func computeDelta(project projectagg.Project, branch string, fingerprints []string, archDelta ArchDeltaInput) Delta {
	baseline := project.Baseline(branch)

	classified := tracking.ClassifyIdentifiers(fingerprints, baseline.Fingerprints())

	return Delta{
		NewCount:        classified.NewCount(),
		FixedCount:      classified.ResolvedCount(),
		ExistingCount:   classified.ExistingCount(),
		NewFingerprints: classified.NewIdentifiers(),
		HasPrevious:     baseline.HasPrevious(),

		PreviousCoveragePercent: baseline.CoveragePercent(),
		PreviousFileCoverage:    toEvidenceFileCoverage(baseline.FileCoverage()),

		NewViolationsCount:      archDelta.NewCount,
		FixedViolationsCount:    archDelta.FixedCount,
		ExistingViolationsCount: archDelta.ExistingCount,
		NewViolationIDs:         archDelta.NewIDs,
		HasArchPrevious:         archDelta.NewCount > 0 || archDelta.FixedCount > 0 || archDelta.ExistingCount > 0,
	}
}

func toEvidenceFileCoverage(entries []projectvo.FileCoverageEntry) []evidencedto.FileCoverage {
	if len(entries) == 0 {
		return nil
	}
	out := make([]evidencedto.FileCoverage, 0, len(entries))
	for _, e := range entries {
		out = append(out, evidencedto.FileCoverage{
			FilePath:  e.FilePath(),
			Covered:   e.Covered(),
			Uncovered: e.Uncovered(),
		})
	}
	return out
}

func updateBaseline(ctx context.Context, projects projectrepo.ProjectRepository, project projectagg.Project, branch, outcomeStr string, fingerprints, archIDs []string, quick, coverageMeasured bool, coveragePercent float64, fileCoverage []projectvo.FileCoverageEntry, log *slog.Logger) bool {
	outcome, err := verdict.NewOutcome(outcomeStr)
	if err != nil {
		return false
	}

	effectiveCoveragePercent := &coveragePercent
	effectiveFileCoverage := fileCoverage
	existing := project.Baseline(branch)
	if quick || !coverageMeasured {
		effectiveCoveragePercent = existing.CoveragePercent()
		effectiveFileCoverage = existing.FileCoverage()
	}

	if project.SeedBaselineIfAbsent(branch, fingerprints, archIDs, effectiveCoveragePercent, effectiveFileCoverage) {
		if branch != project.DefaultBranch() && !project.Baseline(project.DefaultBranch()).HasPrevious() {
			project.SeedBaselineIfAbsent(project.DefaultBranch(), fingerprints, archIDs, effectiveCoveragePercent, effectiveFileCoverage)
			log.Info("seeded default branch baseline from feature branch analysis",
				"branch", branch, "defaultBranch", project.DefaultBranch())
		}
		if err := projects.Save(ctx, project); err != nil {
			log.Warn("failed to save baseline", "error", err)
			return false
		}
		return true
	}

	if outcome.ShouldRecordAsBaseline() {
		project.UpdateBaseline(branch, fingerprints, archIDs, effectiveCoveragePercent, effectiveFileCoverage)
	} else {
		project.RatchetBaseline(branch, fingerprints, archIDs)
	}

	if err := projects.Save(ctx, project); err != nil {
		log.Warn("failed to save baseline", "error", err)
	}
	return false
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

func extractArchIDStrings(evidences []evidence.Evidence) []string {
	for _, ev := range evidences {
		ac, ok := ev.Content().(architecture.Content)
		if !ok {
			continue
		}
		ids := make([]string, 0, len(ac.Violations()))
		for _, v := range ac.Violations() {
			ids = append(ids, v.Rule()+":"+v.SourcePkg()+":"+v.TargetPkg())
		}
		return ids
	}
	return nil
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
