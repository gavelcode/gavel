package collectevidence

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

const DefaultTestSizeFilters = "small,medium"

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
	submissions    BridgeSubmissions
	batcher        Batcher
}

type HandlerOption func(*Handler)

func WithChangedLinesSource(cls ChangedLinesSource) HandlerOption {
	return func(h *Handler) { h.changedLines = cls }
}

func WithToolExecutionParser(p ToolExecutionParser) HandlerOption {
	return func(h *Handler) { h.toolExecution = p }
}

func WithBridgeCollector(b BridgeCollector, submissions BridgeSubmissions) HandlerOption {
	if b == nil || submissions == nil {
		panic("collectevidence: WithBridgeCollector requires a collector and the reader of its submissions")
	}
	return func(h *Handler) {
		h.bridges = b
		h.submissions = submissions
	}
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
	if (handler.findings != nil || handler.bridges != nil) && handler.parseFindings == nil {
		panic("collectevidence: a findings or bridge collector requires the parsefindings handler")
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

	found, err := h.collectFindings(ctx, cmd, targets)
	if err != nil {
		return Result{}, err
	}
	buildWarning, unanalyzedTools := found.buildWarning, found.unreported

	bridged, err := h.collectBridges(ctx, cmd, targets)
	if err != nil {
		return Result{}, err
	}
	catalogSARIF := found.rawFiles
	findingsEvidences := append(found.evidences, bridged.Evidences...)
	rawSARIF := append(append([]RawFile(nil), found.rawFiles...), bridged.RawFiles...)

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

	var coverage coverageOutcome
	var architecture architectureOutcome

	if !cmd.Quick() {
		coverage, err = h.collectCoverage(ctx, cmd, scope, targets, &evidences)
		if err != nil {
			return Result{}, err
		}
	}
	rawLCOV := coverage.raw

	architecture, err = h.collectArchitecture(ctx, cmd, targets, &evidences)
	if err != nil {
		return Result{}, err
	}
	unanalyzedTools = append(unanalyzedTools, architecture.unreported...)

	if buildWarning == "" {
		buildWarning = architecture.buildWarning
	}
	if buildWarning == "" {
		buildWarning = coverage.buildWarning
	}
	if buildWarning != "" {
		unanalyzedTools = nil
		evidences = append(evidences, failedBuildEvidence())
	} else if len(cmd.ScopedTargets()) == 0 {
		evidences = appendUnanalyzedTools(evidences, unanalyzedTools)
	}

	newCode, err := h.collectNewCode(ctx, cmd, scope, coverage.lines, &evidences)
	if err != nil {
		return Result{}, err
	}

	return Result{
		Evidences:            evidences,
		FindingsCount:        findingsCount,
		ViolationsCount:      len(architecture.violations),
		CovPercent:           coverage.percent,
		NCCPercent:           newCode.percent,
		NewCodeUnmeasured:    newCode.unmeasured,
		NewCodeReason:        newCode.reason,
		NewCodeBranchMissing: newCode.branchMissing,
		CoverageByFile:       coverage.byFile,
		RawSARIF:             rawSARIF,
		RawLCOV:              rawLCOV,
		SARIFDocs:            sarifDocs,
		Findings:             allFindings,
		Violations:           architecture.violations,
		BuildWarning:         buildWarning,
		CoverageWarning:      coverage.warning,
		CoverageReason:       coverage.reason,
		NoCoverageData:       !cmd.Quick() && rawLCOV == nil,
		CoverageEmpty:        coverage.empty,
		NewCodeMeasured:      newCode.measured,
		Tests:                coverage.tests,
		FailedTests:          coverage.failedTests,
		UnanalyzedTools:      unanalyzedTools,
		ReportedTools:        reportedTools(found, bridged),
		LabelsBySource:       found.labels.lists(),
		PackagesBySource:     packagesBySource(bridged, architecture),
	}, nil
}

type newCodeOutcome struct {
	percent       float64
	unmeasured    bool
	measured      bool
	reason        string
	branchMissing bool
}

type branchNotFound interface {
	error
	BranchNotFound() bool
}

func (h *Handler) collectNewCode(ctx context.Context, cmd Command, scope targetscope.Scope, lines map[string]map[int]int, evidences *[]evidencedto.Evidence) (newCodeOutcome, error) {
	if cmd.Quick() || lines == nil || h.measureNewCode == nil || h.changedLines == nil {
		return newCodeOutcome{}, nil
	}
	answer, err := h.knownChangedLines(ctx, cmd)
	if err != nil {
		return newCodeOutcome{}, err
	}
	if answer.unknown != nil {
		var missing branchNotFound
		return newCodeOutcome{unmeasured: true, reason: answer.unknown.Error(), branchMissing: errors.As(answer.unknown, &missing) && missing.BranchNotFound()}, nil
	}
	changed := answer.lines
	if len(changed) == 0 {
		*evidences = append(*evidences, evidencedto.Evidence{
			Subtype:         evidence.SubtypeNewCodeCoverage.String(),
			Source:          "gavel",
			CollectedAt:     time.Now().UTC(),
			NewCodeCoverage: &evidencedto.NewCodeCoverage{},
		})
		return newCodeOutcome{}, nil
	}
	nccCmd, err := measurenewcode.NewQuery(lines, changed, scope, cmd.Workspace(), cmd.Languages())
	if err != nil {
		return newCodeOutcome{}, fmt.Errorf("new code coverage: %w", err)
	}
	nccRes, err := h.measureNewCode.Execute(ctx, nccCmd)
	if err != nil {
		return newCodeOutcome{}, fmt.Errorf("new code coverage: %w", err)
	}
	*evidences = append(*evidences, nccRes.Evidence)
	return newCodeOutcome{percent: nccRes.Percent, measured: nccRes.Measured}, nil
}

func noTestsReason(options CoverageOptions) string {
	if options.TestTagFilters == "" {
		return fmt.Sprintf("no test of the sizes %q was found; change them with coverage_options.test_size_filters in gavel.yaml", options.TestSizeFilters)
	}
	return fmt.Sprintf("no test of the sizes %q with the tags %q was found; change them with coverage_options.test_size_filters and coverage_options.test_tag_filters in gavel.yaml", options.TestSizeFilters, options.TestTagFilters)
}

func coverageOptionsOf(cmd Command, scope targetscope.Scope) CoverageOptions {
	options := cmd.CoverageOptions()
	if options.TestSizeFilters == "" {
		options.TestSizeFilters = DefaultTestSizeFilters
	}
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

type changedLinesAnswer struct {
	lines   map[string][]int
	unknown error
}

func (h *Handler) knownChangedLines(ctx context.Context, cmd Command) (changedLinesAnswer, error) {
	changed, err := h.changedLines.ChangedLines(ctx, cmd.Workspace(), cmd.DefaultBranch())
	if err != nil {
		if interrupted := interruptedBy(ctx, "looking for the lines changed since "+cmd.DefaultBranch(), err); interrupted != nil {
			return changedLinesAnswer{}, interrupted
		}
		return changedLinesAnswer{unknown: err}, nil
	}
	return changedLinesAnswer{lines: changed}, nil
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

type coverageOutcome struct {
	percent float64
	byFile  []evidencedto.FileCoverage
	raw     []byte
	lines   map[string]map[int]int
	warning CoverageWarning
	reason  string
	tests   TestOutcome
	empty   bool

	failedTests  []string
	buildWarning string
}

func (h *Handler) collectCoverage(ctx context.Context, cmd Command, scope targetscope.Scope, targets []string, evidences *[]evidencedto.Evidence) (coverageOutcome, error) {
	if h.coverage == nil {
		return coverageOutcome{}, nil
	}
	options := coverageOptionsOf(cmd, scope)
	collected, err := h.coverage.CollectCoverage(ctx, cmd.Workspace(), targets, cmd.BazelConfigs(), options)
	if err != nil {
		return coverageOutcome{}, fmt.Errorf("coverage: %w", err)
	}
	outcome := coverageOutcome{warning: collected.Warning, reason: collected.Reason, tests: collected.Tests, failedTests: collected.FailedTests, buildWarning: collected.BuildWarning}
	if outcome.warning == CoverageWarningNoTests && outcome.reason == "" {
		outcome.reason = noTestsReason(options)
	}
	data := collected.Data
	if data == nil {
		return outcome, nil
	}

	covCmd, err := parsecov.NewQuery(data, "lcov", "bazel", parsecov.WithSources(cmd.Workspace(), cmd.Languages()))
	if err != nil {
		return coverageOutcome{}, fmt.Errorf("build coverage query: %w", err)
	}
	covRes, err := h.parseCoverage.Execute(ctx, covCmd)
	if err != nil {
		return coverageOutcome{}, fmt.Errorf("parse coverage: %w", err)
	}

	*evidences = append(*evidences, covRes.Evidence)
	outcome.percent = covRes.Percent
	outcome.empty = !covRes.Measured
	outcome.byFile = covRes.Evidence.Coverage.ByFile
	outcome.raw = data
	outcome.lines = covRes.Lines
	return outcome, nil
}

func reportedTools(found collectedFindings, bridged BridgeResult) []string {
	reported := slices.Clone(found.reported)
	for _, raw := range bridged.RawFiles {
		if !slices.Contains(reported, raw.Source) {
			reported = append(reported, raw.Source)
		}
	}
	return reported
}

func packagesBySource(bridged BridgeResult, architecture architectureOutcome) map[string][]string {
	return reportedOn(nil).addAll(bridged.Packages).addAll(architecture.packages).lists()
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

const unanalyzedToolReason = "analysed nothing in this project: take it out of tooling, or correct the pattern of the project"

func failedBuildEvidence() evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     evidence.SubtypeToolExecution.String(),
		Source:      "bazel",
		CollectedAt: time.Now(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{
			Tool:       "bazel",
			Reason:     "the build failed, so what did not build was not analysed",
			Provenance: evidence.ProvenanceCatalog.String(),
		}}},
	}
}

type architectureOutcome struct {
	buildWarning string
	violations   []evidencedto.Violation
	unreported   []string
	packages     map[string][]string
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
	outcome := architectureOutcome{buildWarning: run.BuildWarning, unreported: run.Unreported, packages: run.Packages}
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
