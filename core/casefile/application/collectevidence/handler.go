package collectevidence

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
)

type Handler struct {
	findings       FindingsCollector
	coverage       CoverageCollector
	architecture   ArchitectureCollector
	parseFindings  *parsefind.Handler
	parseCoverage  *parsecov.Handler
	measureNewCode *measurenewcode.Handler
	changedLines   ChangedLinesSource
	perLine        measurenewcode.PerLineParser
	toolExecution  ToolExecutionParser
	bridges        BridgeCollector
	batcher        Batcher
}

type HandlerOption func(*Handler)

func WithChangedLinesSource(cls ChangedLinesSource) HandlerOption {
	return func(h *Handler) { h.changedLines = cls }
}

func WithPerLineParser(p measurenewcode.PerLineParser) HandlerOption {
	return func(h *Handler) { h.perLine = p }
}

func WithToolExecutionParser(p ToolExecutionParser) HandlerOption {
	return func(h *Handler) { h.toolExecution = p }
}

func WithBridgeCollector(b BridgeCollector) HandlerOption {
	return func(h *Handler) { h.bridges = b }
}

func WithBatcher(b Batcher) HandlerOption {
	return func(h *Handler) { h.batcher = b }
}

func NewHandler(
	findings FindingsCollector,
	coverage CoverageCollector,
	architecture ArchitectureCollector,
	parseFindings *parsefind.Handler,
	parseCoverage *parsecov.Handler,
	measureNewCode *measurenewcode.Handler,
	opts ...HandlerOption,
) *Handler {
	handler := &Handler{
		findings:       findings,
		coverage:       coverage,
		architecture:   architecture,
		parseFindings:  parseFindings,
		parseCoverage:  parseCoverage,
		measureNewCode: measureNewCode,
	}
	for _, o := range opts {
		o(handler)
	}
	return handler
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	targets := cmd.ScopedTargets()
	if len(targets) == 0 {
		targets = []string{cmd.TargetPattern()}
		for _, exclude := range cmd.ExcludePatterns() {
			targets = append(targets, "-"+exclude)
		}
	}

	if h.batcher != nil {
		end := h.batcher.Begin(CollectionPlan{
			Workspace:     cmd.Workspace(),
			Targets:       targets,
			ToolSelection: cmd.ToolSelection(),
			Bridges:       cmd.Bridges(),
			BazelConfigs:  cmd.BazelConfigs(),
		})
		defer end()
	}

	findingsEvidences, rawSARIF, buildWarning, unanalyzedTools, err := h.collectFindings(ctx, cmd, targets)
	if err != nil {
		return Result{}, fmt.Errorf("findings: %w", err)
	}

	bridged, err := h.collectBridges(ctx, cmd, targets)
	if err != nil {
		return Result{}, fmt.Errorf("bridges: %w", err)
	}
	catalogSARIF := rawSARIF
	findingsEvidences = append(findingsEvidences, bridged.Evidences...)
	rawSARIF = append(append([]RawFile(nil), rawSARIF...), bridged.RawFiles...)

	allFindings := evidencedto.ExtractFindings(findingsEvidences)
	findingsCount := len(allFindings)

	var sarifDocs [][]byte
	for _, rf := range rawSARIF {
		sarifDocs = append(sarifDocs, rf.Data)
	}

	var evidences []evidencedto.Evidence
	evidences = append(evidences, findingsEvidences...)
	evidences = h.appendToolExecutionEvidence(evidences, catalogSARIF)

	var covPercent float64
	var rawLCOV []byte
	var coverageWarning CoverageWarning
	var tests TestOutcome
	var architecture architectureOutcome

	if !cmd.Quick() {
		covPercent, rawLCOV, coverageWarning, tests, err = h.collectCoverage(ctx, cmd, targets, &evidences)
		if err != nil {
			return Result{}, err
		}

	}

	architecture, err = h.collectArchitecture(ctx, cmd, targets, &evidences)
	if err != nil {
		return Result{}, err
	}

	if buildWarning == "" {
		buildWarning = architecture.buildWarning
	}
	if buildWarning != "" {
		evidences = append(evidences, failedBuildEvidence())
	}

	coverageByFile, err := h.coverageByFile(rawLCOV)
	if err != nil {
		return Result{}, err
	}

	newCode, err := h.collectNewCode(ctx, cmd, rawLCOV, &evidences)
	if err != nil {
		return Result{}, err
	}

	return Result{
		Evidences:         evidences,
		FindingsCount:     findingsCount,
		ViolationsCount:   architecture.newCount,
		CovPercent:        covPercent,
		NCCPercent:        newCode.percent,
		NewCodeUnmeasured: newCode.unmeasured,
		CoverageByFile:    coverageByFile,
		RawSARIF:          rawSARIF,
		RawLCOV:           rawLCOV,
		SARIFDocs:         sarifDocs,
		Findings:          allFindings,
		Fingerprints:      evidencedto.ExtractFingerprints(allFindings),
		Violations:        evidencedto.ExtractViolations(architecture.newOnly),
		ArchIDs:           architecture.ids,
		ArchEvidence:      architecture.full,
		ArchDelta:         architecture.delta,
		BuildWarning:      buildWarning,
		CoverageWarning:   coverageWarning,
		NoCoverageData:    !cmd.Quick() && rawLCOV == nil,
		Tests:             tests,
		UnanalyzedTools:   unanalyzedTools,
	}, nil
}

type newCodeOutcome struct {
	percent    float64
	unmeasured bool
}

func (h *Handler) collectNewCode(ctx context.Context, cmd Command, rawLCOV []byte, evidences *[]evidencedto.Evidence) (newCodeOutcome, error) {
	if cmd.Quick() || rawLCOV == nil || h.measureNewCode == nil || h.changedLines == nil {
		return newCodeOutcome{}, nil
	}
	changed, known := h.knownChangedLines(ctx, cmd)
	if !known {
		return newCodeOutcome{unmeasured: true}, nil
	}
	if len(changed) == 0 {
		*evidences = append(*evidences, evidencedto.Evidence{
			Subtype:         evidence.SubtypeNewCodeCoverage.String(),
			Source:          "gavel",
			CollectedAt:     time.Now().UTC(),
			NewCodeCoverage: &evidencedto.NewCodeCoverage{},
		})
		return newCodeOutcome{}, nil
	}
	nccCmd, err := measurenewcode.NewQuery(rawLCOV, changed)
	if err != nil {
		return newCodeOutcome{}, fmt.Errorf("new code coverage: %w", err)
	}
	nccRes, err := h.measureNewCode.Execute(ctx, nccCmd)
	if err != nil {
		return newCodeOutcome{}, fmt.Errorf("new code coverage: %w", err)
	}
	*evidences = append(*evidences, nccRes.Evidence)
	return newCodeOutcome{percent: nccRes.Percent}, nil
}

func (h *Handler) knownChangedLines(ctx context.Context, cmd Command) (map[string][]int, bool) {
	changed, err := h.changedLines.ChangedLines(ctx, cmd.Workspace(), cmd.DefaultBranch())
	if err != nil {
		return nil, false
	}
	return changed, true
}

func (h *Handler) appendToolExecutionEvidence(evidences []evidencedto.Evidence, rawSARIF []RawFile) []evidencedto.Evidence {
	if h.toolExecution == nil {
		return evidences
	}
	var failures []evidencedto.ToolFailure
	for _, raw := range rawSARIF {
		parsed, err := h.toolExecution.ParseToolExecutions(raw.Data)
		if err != nil {
			continue
		}
		failures = append(failures, parsed...)
	}
	if len(failures) == 0 {
		return evidences
	}
	return append(evidences, evidencedto.Evidence{
		Subtype:       evidence.SubtypeToolExecution.String(),
		Source:        "sarif",
		CollectedAt:   time.Now(),
		ToolExecution: &evidencedto.ToolExecution{Failures: failures},
	})
}

func (h *Handler) collectBridges(ctx context.Context, cmd Command, targets []string) (BridgeResult, error) {
	bridges := cmd.Bridges()
	if h.bridges == nil || len(bridges) == 0 {
		return BridgeResult{}, nil
	}
	return h.bridges.CollectBridges(ctx, cmd.Workspace(), targets, bridges, cmd.BazelConfigs())
}

func (h *Handler) collectFindings(ctx context.Context, cmd Command, targets []string) ([]evidencedto.Evidence, []RawFile, string, []string, error) {
	if h.findings == nil {
		return nil, nil, "", nil, nil
	}
	return h.findings.CollectFindings(ctx, cmd.Workspace(), targets, cmd.ToolSelection(), cmd.BazelConfigs())
}

func (h *Handler) collectCoverage(ctx context.Context, cmd Command, targets []string, evidences *[]evidencedto.Evidence) (float64, []byte, CoverageWarning, TestOutcome, error) {
	if h.coverage == nil {
		return 0, nil, CoverageWarningNone, TestsNotRun, nil
	}
	collected, err := h.coverage.CollectCoverage(ctx, cmd.Workspace(), targets, cmd.Languages(), cmd.BazelConfigs())
	if err != nil {
		return 0, nil, CoverageWarningNone, TestsNotRun, fmt.Errorf("coverage: %w", err)
	}
	data := collected.Data
	if data == nil {
		return 0, nil, collected.Warning, collected.Tests, nil
	}

	covCmd, err := parsecov.NewQuery(data, "lcov", "bazel")
	if err != nil {
		return 0, nil, CoverageWarningNone, TestsNotRun, err
	}
	covRes, err := h.parseCoverage.Execute(ctx, covCmd)
	if err != nil {
		return 0, nil, CoverageWarningNone, TestsNotRun, err
	}

	*evidences = append(*evidences, covRes.Evidence)
	return covRes.Percent, data, collected.Warning, collected.Tests, nil
}

func (h *Handler) coverageByFile(rawLCOV []byte) ([]evidencedto.FileCoverage, error) {
	if h.perLine == nil || rawLCOV == nil {
		return nil, nil
	}
	perLine, err := h.perLine.ParsePerLine(rawLCOV)
	if err != nil {
		return nil, fmt.Errorf("coverage by file: %w", err)
	}
	return evidencedto.FileCoverageFromPerLine(perLine), nil
}

func failedBuildEvidence() evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     evidence.SubtypeToolExecution.String(),
		Source:      "bazel",
		CollectedAt: time.Now(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{
			Tool:       "bazel",
			Reason:     "some targets failed to build, so they were not analyzed",
			Provenance: evidence.ProvenanceCatalog.String(),
		}}},
	}
}

type architectureOutcome struct {
	buildWarning string
	newOnly      *evidencedto.Evidence
	full         *evidencedto.Evidence
	newCount     int
	ids          []string
	delta        evidencedto.ViolationsDelta
}

func (h *Handler) collectArchitecture(ctx context.Context, cmd Command, targets []string, evidences *[]evidencedto.Evidence) (architectureOutcome, error) {
	if h.architecture == nil {
		return architectureOutcome{}, nil
	}
	archEv, run, err := h.architecture.CollectViolations(ctx, cmd.Workspace(), targets, cmd.ToolSelection(), cmd.BazelConfigs())
	if err != nil {
		return architectureOutcome{}, fmt.Errorf("architecture: %w", err)
	}
	if archEv == nil {
		return architectureOutcome{buildWarning: run.BuildWarning}, nil
	}

	violations := evidencedto.ExtractViolations(archEv)
	outcome := architectureOutcome{
		buildWarning: run.BuildWarning,
		newOnly:      archEv,
		full:         archEv,
		newCount:     len(violations),
		ids:          evidencedto.ExtractArchIDs(violations),
	}

	if !cmd.Absolute() {
		classified := tracking.ClassifyIdentifiers(outcome.ids, cmd.BaselineArchIDs())
		newIDs := classified.NewIdentifiers()
		outcome.newOnly = evidencedto.FilterNewViolations(archEv, newIDs)
		outcome.newCount = len(newIDs)
		outcome.delta = evidencedto.ViolationsDelta{
			NewCount:      classified.NewCount(),
			FixedCount:    classified.ResolvedCount(),
			ExistingCount: classified.ExistingCount(),
			NewIDs:        newIDs,
		}
	}

	*evidences = append(*evidences, *outcome.newOnly)
	return outcome, nil
}
