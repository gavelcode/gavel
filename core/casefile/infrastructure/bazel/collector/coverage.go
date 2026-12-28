package collector

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type BazelCoverageCollector struct {
	runner AnalysisRunner
}

func NewBazelCoverageCollector(r AnalysisRunner) *BazelCoverageCollector {
	return &BazelCoverageCollector{runner: r}
}

func (c *BazelCoverageCollector) CollectCoverage(ctx context.Context, workspace string, targets []string, bazelConfigs []string, options collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	config := runner.AnalysisConfig{
		Workspace:             workspace,
		Targets:               targets,
		IncludeCoverage:       true,
		BazelConfigs:          bazelConfigs,
		TestSizeFilters:       options.TestSizeFilters,
		TestTagFilters:        options.TestTagFilters,
		InstrumentationFilter: options.InstrumentationFilter,
	}

	result, err := c.runner.RunAnalysis(ctx, config)
	if err != nil {
		return collectevidence.CoverageResult{}, fmt.Errorf("run coverage: %w", err)
	}
	return collectevidence.CoverageResult{Data: result.CoverageData, Warning: coverageWarningKind(result.CoverageWarning), Reason: coverageReason(result.CoverageWarning, options), Tests: testOutcomeOf(result.Tests)}, nil
}

func testOutcomeOf(outcome runner.TestOutcome) collectevidence.TestOutcome {
	switch outcome {
	case runner.TestsPassed:
		return collectevidence.TestsPassed
	case runner.TestsFailed:
		return collectevidence.TestsFailed
	case runner.TestsIncomplete:
		return collectevidence.TestsIncomplete
	case runner.TestsNotRun:
	}
	return collectevidence.TestsNotRun
}

func coverageWarningKind(warning error) collectevidence.CoverageWarning {
	switch {
	case warning == nil:
		return collectevidence.CoverageWarningNone
	case errors.Is(warning, runner.ErrCoverageTestsFailed):
		return collectevidence.CoverageWarningTestsFailed
	case errors.Is(warning, runner.ErrCoverageNoTests):
		return collectevidence.CoverageWarningNoTests
	default:
		return collectevidence.CoverageWarningPartial
	}
}

func coverageReason(warning error, options collectevidence.CoverageOptions) string {
	if errors.Is(warning, runner.ErrCoverageNoTests) {
		return fmt.Sprintf("no test of the sizes %q was found; change them with coverage_options.test_size_filters in gavel.yaml", options.TestSizeFilters)
	}
	if warning == nil || errors.Is(warning, runner.ErrCoverageTestsFailed) {
		return ""
	}
	return warning.Error()
}
