package collectevidence

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Handler struct {
	findings       FindingsCollector
	coverage       CoverageCollector
	architecture   ArchitectureCollector
	parseFindings  *parsefind.Handler
	parseCoverage  *parsecov.Handler
	measureNewCode *measurenewcode.Handler
	changedLines   ChangedLinesSource
	toolExecution  ToolExecutionParser
	bridges        BridgeCollector
	batcher        Batcher
}

type HandlerOption func(*Handler)

func WithChangedLinesSource(cls ChangedLinesSource) HandlerOption {
	return func(h *Handler) { h.changedLines = cls }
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
	scope, err := newCodeScope(cmd)
	if err != nil {
		return Result{}, fmt.Errorf("read the scope of the project: %w", err)
	}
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
			Coverage:      coverageOptionsOf(cmd, scope),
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
	evidences, err = h.appendToolExecutionEvidence(evidences, catalogSARIF)
	if err != nil {
		return Result{}, err
	}
	if len(cmd.ScopedTargets()) == 0 {
		evidences = appendUnanalyzedTools(evidences, unanalyzedTools)
	}

	var covPercent float64
	var coverageByFile []evidencedto.FileCoverage
	var rawLCOV []byte
	var coverageWarning CoverageWarning
	var tests TestOutcome
	var architecture architectureOutcome

	if !cmd.Quick() {
		covPercent, coverageByFile, rawLCOV, coverageWarning, tests, err = h.collectCoverage(ctx, cmd, scope, targets, &evidences)
		if err != nil {
			return Result{}, err
		}

	}

	architecture, err = h.collectArchitecture(ctx, cmd, targets, &evidences)
	if err != nil {
		return Result{}, err
	}
	unanalyzedTools = append(unanalyzedTools, architecture.unreported...)
	if len(cmd.ScopedTargets()) == 0 {
		evidences = appendUnanalyzedTools(evidences, architecture.unreported)
	}

	if buildWarning == "" {
		buildWarning = architecture.buildWarning
	}
	if buildWarning != "" {
		evidences = append(evidences, failedBuildEvidence())
	}

	newCode, err := h.collectNewCode(ctx, cmd, scope, rawLCOV, &evidences)
	if err != nil {
		return Result{}, err
	}

	return Result{
		Evidences:         evidences,
		FindingsCount:     findingsCount,
		ViolationsCount:   len(architecture.violations),
		CovPercent:        covPercent,
		NCCPercent:        newCode.percent,
		NewCodeUnmeasured: newCode.unmeasured,
		CoverageByFile:    coverageByFile,
		RawSARIF:          rawSARIF,
		RawLCOV:           rawLCOV,
		SARIFDocs:         sarifDocs,
		Findings:          allFindings,
		Violations:        architecture.violations,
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

func (h *Handler) collectNewCode(ctx context.Context, cmd Command, scope targetscope.Scope, rawLCOV []byte, evidences *[]evidencedto.Evidence) (newCodeOutcome, error) {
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
	nccCmd, err := measurenewcode.NewQuery(rawLCOV, changed, scope, cmd.Workspace(), cmd.Languages())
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

func coverageOptionsOf(cmd Command, scope targetscope.Scope) CoverageOptions {
	options := cmd.CoverageOptions()
	options.InstrumentationFilter = scope.InstrumentationFilter()
	return options
}

func newCodeScope(cmd Command) (targetscope.Scope, error) {
	opts := []targetscope.Option{targetscope.WithInstrumentationFilter(cmd.CoverageOptions().InstrumentationFilter)}
	included := cmd.ScopedTargets()
	if len(included) == 0 {
		included = []string{cmd.TargetPattern()}
	}
	patterns, err := targetscope.ParsePatterns(included)
	if err != nil {
		return targetscope.Scope{}, fmt.Errorf("read the targets to analyse: %w", err)
	}
	excludes, err := targetscope.ParsePatterns(cmd.ExcludePatterns())
	if err != nil {
		return targetscope.Scope{}, fmt.Errorf("read the excludes: %w", err)
	}
	return targetscope.Of(patterns, excludes, opts...), nil
}

func (h *Handler) knownChangedLines(ctx context.Context, cmd Command) (map[string][]int, bool) {
	changed, err := h.changedLines.ChangedLines(ctx, cmd.Workspace(), cmd.DefaultBranch())
	if err != nil {
		return nil, false
	}
	return changed, true
}

func (h *Handler) appendToolExecutionEvidence(evidences []evidencedto.Evidence, rawSARIF []RawFile) ([]evidencedto.Evidence, error) {
	if h.toolExecution == nil {
		return evidences, nil
	}
	var failures []evidencedto.ToolFailure
	for _, raw := range rawSARIF {
		parsed, err := h.toolExecution.ParseToolExecutions(raw.Data)
		if err != nil {
			return nil, fmt.Errorf("read the tool failures of the report %q: %w", raw.Source, err)
		}
		failures = append(failures, parsed...)
	}
	if len(failures) == 0 {
		return evidences, nil
	}
	return append(evidences, evidencedto.Evidence{
		Subtype:       evidence.SubtypeToolExecution.String(),
		Source:        "sarif",
		CollectedAt:   time.Now(),
		ToolExecution: &evidencedto.ToolExecution{Failures: failures},
	}), nil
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

func (h *Handler) collectCoverage(ctx context.Context, cmd Command, scope targetscope.Scope, targets []string, evidences *[]evidencedto.Evidence) (float64, []evidencedto.FileCoverage, []byte, CoverageWarning, TestOutcome, error) {
	if h.coverage == nil {
		return 0, nil, nil, CoverageWarningNone, TestsNotRun, nil
	}
	collected, err := h.coverage.CollectCoverage(ctx, cmd.Workspace(), targets, cmd.BazelConfigs(), coverageOptionsOf(cmd, scope))
	if err != nil {
		return 0, nil, nil, CoverageWarningNone, TestsNotRun, fmt.Errorf("coverage: %w", err)
	}
	data := collected.Data
	if data == nil {
		return 0, nil, nil, collected.Warning, collected.Tests, nil
	}

	covCmd, err := parsecov.NewQuery(data, "lcov", "bazel", parsecov.WithSources(cmd.Workspace(), cmd.Languages()))
	if err != nil {
		return 0, nil, nil, CoverageWarningNone, TestsNotRun, fmt.Errorf("build coverage query: %w", err)
	}
	covRes, err := h.parseCoverage.Execute(ctx, covCmd)
	if err != nil {
		return 0, nil, nil, CoverageWarningNone, TestsNotRun, fmt.Errorf("parse coverage: %w", err)
	}

	*evidences = append(*evidences, covRes.Evidence)
	return covRes.Percent, covRes.Evidence.Coverage.ByFile, data, collected.Warning, collected.Tests, nil
}

func appendUnanalyzedTools(evidences []evidencedto.Evidence, tools []string) []evidencedto.Evidence {
	if len(tools) == 0 {
		return evidences
	}
	failures := make([]evidencedto.ToolFailure, 0, len(tools))
	for _, tool := range tools {
		failures = append(failures, evidencedto.ToolFailure{
			Tool:       tool,
			Reason:     unanalyzedToolReason,
			Degraded:   true,
			Provenance: evidence.ProvenanceCatalog.String(),
		})
	}
	return append(evidences, evidencedto.Evidence{
		Subtype:       evidence.SubtypeToolExecution.String(),
		Source:        "bazel",
		CollectedAt:   time.Now(),
		ToolExecution: &evidencedto.ToolExecution{Failures: failures},
	})
}

const unanalyzedToolReason = "analysed nothing in this project: check that its targets exist, or take it out of tooling"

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
	violations   []evidencedto.Violation
	unreported   []string
}

func (h *Handler) collectArchitecture(ctx context.Context, cmd Command, targets []string, evidences *[]evidencedto.Evidence) (architectureOutcome, error) {
	if h.architecture == nil {
		return architectureOutcome{}, nil
	}
	archEvidences, run, err := h.architecture.CollectViolations(ctx, cmd.Workspace(), targets, cmd.ToolSelection(), cmd.BazelConfigs())
	if err != nil {
		return architectureOutcome{}, fmt.Errorf("architecture: %w", err)
	}
	withFailures, err := h.appendToolExecutionEvidence(*evidences, architectureReports(run))
	if err != nil {
		return architectureOutcome{}, fmt.Errorf("architecture report: %w", err)
	}
	*evidences = withFailures
	outcome := architectureOutcome{buildWarning: run.BuildWarning, unreported: run.Unreported}
	seen := make(map[evidencedto.Violation]struct{})
	for index := range archEvidences {
		*evidences = append(*evidences, archEvidences[index])
		for _, violation := range evidencedto.ExtractViolations(&archEvidences[index]) {
			if _, duplicate := seen[violation]; duplicate {
				continue
			}
			seen[violation] = struct{}{}
			outcome.violations = append(outcome.violations, violation)
		}
	}
	if len(archEvidences) == 0 {
		return outcome, nil
	}
	cycles, err := decideCycles(cmd, run)
	if err != nil {
		return architectureOutcome{}, fmt.Errorf("architecture: %w", err)
	}
	*evidences = append(*evidences, cycles.evidence...)
	outcome.violations = append(outcome.violations, cycles.violations...)
	if len(cycles.unchecked) > 0 {
		*evidences = append(*evidences, evidencedto.Evidence{
			Subtype:       evidence.SubtypeToolExecution.String(),
			Source:        "bazel",
			CollectedAt:   time.Now(),
			ToolExecution: &evidencedto.ToolExecution{Failures: cycles.unchecked},
		})
	}
	return outcome, nil
}

func architectureReports(run ArchitectureRun) []RawFile {
	reports := make([]RawFile, 0, len(run.SARIFDocs))
	for _, doc := range run.SARIFDocs {
		reports = append(reports, RawFile{Data: doc})
	}
	return reports
}
