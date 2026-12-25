package collector

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type AnalysisRunner interface {
	RunAnalysis(ctx context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error)
}

type FindingsParser interface {
	Execute(ctx context.Context, cmd parsefind.Query) (parsefind.Result, error)
}

type BazelFindingsCollector struct {
	runner AnalysisRunner
	parser FindingsParser
}

func NewBazelFindingsCollector(r AnalysisRunner, p FindingsParser) *BazelFindingsCollector {
	return &BazelFindingsCollector{runner: r, parser: p}
}

func (c *BazelFindingsCollector) CollectFindings(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) ([]evidencedto.Evidence, []collectevidence.RawFile, string, []string, error) {
	selected, err := catalog.SelectedAspects(selection, moduledeps.Detect(workspace))
	if err != nil {
		return nil, nil, "", nil, fmt.Errorf("select aspects: %w", err)
	}
	lintAspects := make([]catalog.Aspect, 0, len(selected))
	for _, aspect := range selected {
		if !catalog.IsArchtestAspect(aspect.Name) {
			lintAspects = append(lintAspects, aspect)
		}
	}
	if len(lintAspects) == 0 {
		return nil, nil, "", nil, nil
	}

	config := runner.AnalysisConfig{
		Workspace:    workspace,
		Targets:      targets,
		Aspects:      lintAspects,
		BazelConfigs: bazelConfigs,
	}

	result, err := c.runner.RunAnalysis(ctx, config)
	if err != nil {
		return nil, nil, "", nil, fmt.Errorf("run analysis: %w", err)
	}

	reports := runner.SARIFReportsFromResult(result, lintAspects)

	var evidences []evidencedto.Evidence
	var rawFiles []collectevidence.RawFile
	for _, report := range reports {
		cmd, err := parsefind.NewQuery(report.Data, "sarif", report.Source, "code_quality")
		if err != nil {
			return nil, nil, "", nil, fmt.Errorf("parse report of %s: %w", report.Source, err)
		}
		res, err := c.parser.Execute(ctx, cmd)
		if err != nil {
			return nil, nil, "", nil, fmt.Errorf("parse report of %s: %w", report.Source, err)
		}
		evidences = append(evidences, res.Evidence)
		rawFiles = append(rawFiles, collectevidence.RawFile{
			Format: "sarif",
			Source: report.Source + ".sarif",
			Data:   report.Data,
		})
	}

	var buildWarning string
	if result.BuildWarning != nil {
		buildWarning = result.BuildWarning.Error()
	}
	return evidences, rawFiles, buildWarning, toolNames(runner.ToolsWithoutSubmissions(result, lintAspects)), nil
}

func toolNames(aspectNames []string) []string {
	if aspectNames == nil {
		return nil
	}
	named := make([]string, 0, len(aspectNames))
	for _, aspect := range aspectNames {
		if tool, known := catalog.ToolNameOfAspect(aspect); known {
			named = append(named, tool)
			continue
		}
		named = append(named, aspect)
	}
	return named
}
