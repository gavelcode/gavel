package targetanalyzer

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
	"github.com/usegavel/gavel/core/supporting/application/analyzetarget"
)

type Builder interface {
	Build(ctx context.Context, workspace, target string, languages []string) ([]runner.TargetSARIF, error)
}

type ReportParser interface {
	Parse(ctx context.Context, data []byte) ([]parsefindings.Parsed, error)
	ParseToolExecutions(data []byte) ([]evidencedto.ToolFailure, error)
}

type Analyzer struct {
	builder Builder
	parser  ReportParser
}

func New(builder Builder, parser ReportParser) *Analyzer {
	if builder == nil {
		panic("targetanalyzer: builder must not be nil")
	}
	if parser == nil {
		panic("targetanalyzer: parser must not be nil")
	}
	return &Analyzer{builder: builder, parser: parser}
}

func (a *Analyzer) Analyze(ctx context.Context, workspace, target string, languages []string) (analyzetarget.Analysis, error) {
	reported, err := a.builder.Build(ctx, workspace, target, languages)
	if err != nil {
		return analyzetarget.Analysis{}, fmt.Errorf("build %s for analysis: %w", target, err)
	}
	var analysis analyzetarget.Analysis
	for _, file := range reported {
		parsed, err := a.parser.Parse(ctx, file.Data)
		if err != nil {
			return analyzetarget.Analysis{}, fmt.Errorf("read the report of %s for %s: %w", file.Tool, target, err)
		}
		for _, parsedFinding := range parsed {
			analysis.Findings = append(analysis.Findings, analyzetarget.Finding{
				Tool:        file.Tool,
				RuleID:      parsedFinding.RuleID,
				Severity:    parsedFinding.Severity.String(),
				FilePath:    parsedFinding.FilePath,
				Line:        parsedFinding.Line,
				Message:     parsedFinding.Message,
				Fingerprint: parsedFinding.FingerprintID.Value(),
			})
		}
		failures, err := a.parser.ParseToolExecutions(file.Data)
		if err != nil {
			return analyzetarget.Analysis{}, fmt.Errorf("read how %s ran for %s: %w", file.Tool, target, err)
		}
		for _, failed := range failures {
			analysis.ToolFailures = append(analysis.ToolFailures, analyzetarget.ToolFailure{Tool: failed.Tool, Reason: failed.Reason, Degraded: failed.Degraded})
		}
	}
	return analysis, nil
}
