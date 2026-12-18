package collectevidence

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/application/casefile/classifyarch"
	"github.com/usegavel/gavel/core/application/casefile/evidencedto"
	ingestcov "github.com/usegavel/gavel/core/application/casefile/ingestcoverage"
	ingestfind "github.com/usegavel/gavel/core/application/casefile/ingestfindings"
	"github.com/usegavel/gavel/core/application/casefile/ingestncc"
	"github.com/usegavel/gavel/core/domain/casefile/model/evidence"
)

const percentageMultiplier = 100

type Handler struct {
	findings      FindingsCollector
	coverage      CoverageCollector
	architecture  ArchitectureCollector
	ingestFind    *ingestfind.Handler
	ingestCov     *ingestcov.Handler
	classifyArch  *classifyarch.Handler
	ingestNCC     *ingestncc.Handler
	changedLines  ChangedLinesSource
	perLine       ingestncc.PerLineParser
	toolExecution ToolExecutionParser
	bridges       BridgeCollector
	batcher       Batcher
}

type HandlerOption func(*Handler)

func WithChangedLinesSource(cls ChangedLinesSource) HandlerOption {
	return func(h *Handler) { h.changedLines = cls }
}

func WithPerLineParser(p ingestncc.PerLineParser) HandlerOption {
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
	ingestFind *ingestfind.Handler,
	ingestCov *ingestcov.Handler,
	classifyArch *classifyarch.Handler,
	ingestNCC *ingestncc.Handler,
	opts ...HandlerOption,
) *Handler {
	handler := &Handler{
		findings:     findings,
		coverage:     coverage,
		architecture: architecture,
		ingestFind:   ingestFind,
		ingestCov:    ingestCov,
		classifyArch: classifyArch,
		ingestNCC:    ingestNCC,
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

	if h.batcher != nil && !cmd.Quick() {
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
	// Bridge SARIF was already judged by the bridge collector, which names and marks its failures.
	evidences = h.appendToolExecutionEvidence(evidences, catalogSARIF)

	var covPercent float64
	var rawLCOV []byte
	var coverageWarning CoverageWarning
	var tests TestOutcome
	var archEvidence *evidencedto.Evidence
	var archCount int
	var archIDs []string
	var archDelta classifyarch.Result

	if !cmd.Quick() {
		covPercent, rawLCOV, coverageWarning, tests, err = h.collectCoverage(ctx, cmd, targets, &evidences)
		if err != nil {
			return Result{}, err
		}

		archEvidence, archCount, archIDs, archDelta, err = h.collectArchitecture(ctx, cmd, targets, &evidences)
		if err != nil {
			return Result{}, err
		}
	}

	coverageByFile, err := h.coverageByFile(rawLCOV)
	if err != nil {
		return Result{}, err
	}

	var nccPercent float64
	if !cmd.Quick() && rawLCOV != nil && h.ingestNCC != nil && h.changedLines != nil {
		cl, clErr := h.changedLines.ChangedLines(ctx, cmd.Workspace(), cmd.DefaultBranch())
		if clErr == nil && len(cl) > 0 {
			nccCmd, cmdErr := ingestncc.NewCommand(rawLCOV, cl)
			if cmdErr == nil {
				nccRes, nccErr := h.ingestNCC.Execute(ctx, nccCmd)
				if nccErr == nil {
					nccPercent = nccRes.Percent
					evidences = append(evidences, nccRes.Evidence)
				}
			}
		}
	}

	return Result{
		Evidences:       evidences,
		FindingsCount:   findingsCount,
		ViolationsCount: archCount,
		CovPercent:      covPercent,
		NCCPercent:      nccPercent,
		CoverageByFile:  coverageByFile,
		RawSARIF:        rawSARIF,
		RawLCOV:         rawLCOV,
		SARIFDocs:       sarifDocs,
		Findings:        allFindings,
		Fingerprints:    evidencedto.ExtractFingerprints(allFindings),
		Violations:      evidencedto.ExtractViolations(archEvidence),
		ArchIDs:         archIDs,
		ArchDelta:       archDelta,
		BuildWarning:    buildWarning,
		CoverageWarning: coverageWarning,
		NoCoverageData:  !cmd.Quick() && rawLCOV == nil,
		Tests:           tests,
		UnanalyzedTools: unanalyzedTools,
	}, nil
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

	covCmd, err := ingestcov.NewCommand(data, "lcov", "bazel")
	if err != nil {
		return 0, nil, CoverageWarningNone, TestsNotRun, err
	}
	covRes, err := h.ingestCov.Execute(ctx, covCmd)
	if err != nil {
		return 0, nil, CoverageWarningNone, TestsNotRun, err
	}

	var percent float64
	if covRes.Evidence.Coverage != nil {
		total := covRes.Evidence.Coverage.TotalLines
		covered := covRes.Evidence.Coverage.CoveredLines
		if total > 0 {
			percent = float64(covered) / float64(total) * percentageMultiplier
		}
	}
	*evidences = append(*evidences, covRes.Evidence)
	return percent, data, collected.Warning, collected.Tests, nil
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

func (h *Handler) collectArchitecture(ctx context.Context, cmd Command, targets []string, evidences *[]evidencedto.Evidence) (*evidencedto.Evidence, int, []string, classifyarch.Result, error) {
	if h.architecture == nil {
		return nil, 0, nil, classifyarch.Result{}, nil
	}
	archEv, archDocs, err := h.architecture.CollectViolations(ctx, cmd.Workspace(), targets, cmd.ToolSelection(), cmd.BazelConfigs())
	if err != nil {
		return nil, 0, nil, classifyarch.Result{}, fmt.Errorf("architecture: %w", err)
	}

	_ = archDocs

	if archEv == nil {
		return nil, 0, nil, classifyarch.Result{}, nil
	}

	violations := evidencedto.ExtractViolations(archEv)
	archIDs := evidencedto.ExtractArchIDs(violations)
	archCount := len(violations)

	if !cmd.Absolute() {
		archCmd := classifyarch.NewCommand(archIDs, cmd.BaselineArchIDs())
		classified, _ := h.classifyArch.Execute(ctx, archCmd)
		archEv = evidencedto.FilterNewViolations(archEv, classified.NewIDs)
		archCount = len(classified.NewIDs)
		*evidences = append(*evidences, *archEv)
		return archEv, archCount, archIDs, classified, nil
	}

	*evidences = append(*evidences, *archEv)
	return archEv, archCount, archIDs, classifyarch.Result{}, nil
}
