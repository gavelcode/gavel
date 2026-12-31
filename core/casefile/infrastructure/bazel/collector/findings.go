package collector

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type AnalysisRunner interface {
	RunAnalysis(ctx context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error)
}

type BazelFindingsCollector struct {
	runner AnalysisRunner
}

func NewBazelFindingsCollector(r AnalysisRunner) *BazelFindingsCollector {
	return &BazelFindingsCollector{runner: r}
}

func (c *BazelFindingsCollector) CollectFindings(ctx context.Context, workspace string, targets []string, selection map[string][]string, bazelConfigs []string) (collectevidence.FindingsRun, error) {
	deps, err := moduledeps.Detect(workspace)
	if err != nil {
		return collectevidence.FindingsRun{}, fmt.Errorf("select aspects: %w", err)
	}
	selected, err := catalog.SelectedAspects(selection, deps)
	if err != nil {
		return collectevidence.FindingsRun{}, fmt.Errorf("select aspects: %w", err)
	}
	lintAspects := make([]catalog.Aspect, 0, len(selected))
	for _, aspect := range selected {
		if !catalog.IsArchtestAspect(aspect.Name) {
			lintAspects = append(lintAspects, aspect)
		}
	}
	if len(lintAspects) == 0 {
		return collectevidence.FindingsRun{}, nil
	}

	result, err := c.runner.RunAnalysis(ctx, runner.AnalysisConfig{
		Workspace:    workspace,
		Targets:      targets,
		Aspects:      lintAspects,
		BazelConfigs: bazelConfigs,
	})
	if err != nil {
		return collectevidence.FindingsRun{}, fmt.Errorf("run analysis: %w", err)
	}

	reported, err := inScope(workspace, targets, result.SARIFFiles)
	if err != nil {
		return collectevidence.FindingsRun{}, err
	}
	result.SARIFFiles = reported

	run := collectevidence.FindingsRun{Unreported: toolNames(runner.ToolsWithoutSubmissions(result, lintAspects))}
	for _, report := range runner.SARIFReportsFromResult(result, lintAspects) {
		run.Reports = append(run.Reports, collectevidence.FindingsReport{Source: report.Source, Data: report.Data, Labels: report.Labels})
	}
	if result.BuildWarning != nil {
		run.BuildWarning = result.BuildWarning.Error()
	}
	return run, nil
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
