package targetanalyzer

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
	"github.com/usegavel/gavel/core/supporting/application/analyzetarget"
)

type Builder interface {
	Build(ctx context.Context, workspace, target string, languages []string) ([]runner.TargetSARIF, error)
}

type Analyzer struct {
	builder Builder
}

func New(builder Builder) *Analyzer {
	if builder == nil {
		panic("targetanalyzer: builder must not be nil")
	}
	return &Analyzer{builder: builder}
}

func (a *Analyzer) Analyze(ctx context.Context, workspace, target string, languages []string) ([]analyzetarget.Finding, error) {
	reported, err := a.builder.Build(ctx, workspace, target, languages)
	if err != nil {
		return nil, fmt.Errorf("build %s for analysis: %w", target, err)
	}
	parser := sarif.NewParser()
	var findings []analyzetarget.Finding
	for _, file := range reported {
		parsed, err := parser.Parse(ctx, file.Data)
		if err != nil {
			continue
		}
		for _, parsedFinding := range parsed {
			findings = append(findings, analyzetarget.Finding{
				Tool:        file.Tool,
				RuleID:      parsedFinding.RuleID,
				Severity:    parsedFinding.Severity.String(),
				FilePath:    parsedFinding.FilePath,
				Line:        parsedFinding.Line,
				Message:     parsedFinding.Message,
				Fingerprint: parsedFinding.FingerprintID.Value(),
			})
		}
	}
	return findings, nil
}
