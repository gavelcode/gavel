package collector

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/moduledeps"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

const bridgeAspectPrefix = "bridge:"

type Runner interface {
	AnalysisRunner
	BridgeRunner
}

type BatchRunner struct {
	inner Runner

	mu    sync.Mutex
	plans map[string]*batchPlan
}

type batchPlan struct {
	plan collectevidence.CollectionPlan

	lintOnce    sync.Once
	lint        *runner.AnalysisResult
	lintErr     error
	soloBridges bool

	coverageOnce sync.Once
	coverage     *runner.AnalysisResult
	coverageErr  error
}

func NewBatchRunner(inner Runner) *BatchRunner {
	return &BatchRunner{inner: inner, plans: make(map[string]*batchPlan)}
}

func (b *BatchRunner) Begin(plan collectevidence.CollectionPlan) func() {
	key := planKey(plan.Workspace, plan.Targets, plan.BazelConfigs)
	entry := &batchPlan{plan: plan}
	b.mu.Lock()
	b.plans[key] = entry
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.plans[key] == entry {
			delete(b.plans, key)
		}
	}
}

func (b *BatchRunner) RunAnalysis(ctx context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	entry := b.lookup(config.Workspace, config.Targets, config.BazelConfigs)
	if entry == nil {
		result, err := b.inner.RunAnalysis(ctx, config)
		if err != nil {
			return nil, fmt.Errorf("run analysis: %w", err)
		}
		return result, nil
	}
	served := &runner.AnalysisResult{SARIFFiles: make(map[string][]runner.SARIFFile)}
	if len(config.Aspects) > 0 {
		lint, err := b.lintRun(ctx, entry)
		if err != nil {
			return nil, err
		}
		served.BuildWarning = lint.BuildWarning
		for _, aspect := range config.Aspects {
			if files, ok := lint.SARIFFiles[aspect.Name]; ok {
				served.SARIFFiles[aspect.Name] = files
			}
		}
	}
	if config.IncludeCoverage {
		coverage, err := b.coverageRun(ctx, entry)
		if err != nil {
			return nil, err
		}
		if served.BuildWarning == nil {
			served.BuildWarning = coverage.BuildWarning
		}
		served.CoverageData = coverage.CoverageData
		served.CoverageWarning = coverage.CoverageWarning
		served.Tests = coverage.Tests
		served.FailedTests = coverage.FailedTests
	}
	return served, nil
}

func (b *BatchRunner) runBridgeAlone(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	result, err := b.inner.RunBridge(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("run bridge %s: %w", config.Aspect, err)
	}
	return result, nil
}

func (b *BatchRunner) RunBridge(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	entry := b.lookup(config.Workspace, config.Targets, config.BazelConfigs)
	if entry == nil || !slices.ContainsFunc(entry.plan.Bridges, func(spec collectevidence.BridgeSpec) bool { return spec.Aspect == config.Aspect }) {
		return b.runBridgeAlone(ctx, config)
	}
	lint, err := b.lintRun(ctx, entry)
	if entry.soloBridges {
		return b.runBridgeAlone(ctx, config)
	}
	if err != nil {
		return nil, err
	}
	files := lint.SARIFFiles[bridgeAspectPrefix+config.Aspect]
	if len(files) == 0 {
		return nil, fmt.Errorf("bridge %s: %w", config.Aspect, runner.NoBridgeSubmissionsError(config.SARIFSuffix))
	}
	return &runner.BridgeResult{Files: files}, nil
}

func (b *BatchRunner) lookup(workspace string, targets, configs []string) *batchPlan {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.plans[planKey(workspace, targets, configs)]
}

func (b *BatchRunner) lintRun(ctx context.Context, entry *batchPlan) (*runner.AnalysisResult, error) {
	entry.lintOnce.Do(func() { b.runLint(ctx, entry) })
	return entry.lint, entry.lintErr
}

func (b *BatchRunner) coverageRun(ctx context.Context, entry *batchPlan) (*runner.AnalysisResult, error) {
	entry.coverageOnce.Do(func() {
		entry.coverage, entry.coverageErr = b.inner.RunAnalysis(ctx, runner.AnalysisConfig{
			Workspace:             entry.plan.Workspace,
			Targets:               entry.plan.Targets,
			IncludeCoverage:       true,
			BazelConfigs:          entry.plan.BazelConfigs,
			TestSizeFilters:       entry.plan.Coverage.TestSizeFilters,
			TestTagFilters:        entry.plan.Coverage.TestTagFilters,
			InstrumentationFilter: entry.plan.Coverage.InstrumentationFilter,
		})
	})
	return entry.coverage, entry.coverageErr
}

func (b *BatchRunner) runLint(ctx context.Context, entry *batchPlan) {
	plan := entry.plan
	deps, err := moduledeps.Detect(plan.Workspace)
	if err != nil {
		entry.lintErr = fmt.Errorf("select aspects: %w", err)
		return
	}
	selected, err := catalog.SelectedAspects(plan.ToolSelection, deps)
	if err != nil {
		entry.lintErr = err
		return
	}
	all := slices.Clone(selected)
	for _, spec := range plan.Bridges {
		all = append(all, catalog.Aspect{
			Name:        bridgeAspectPrefix + spec.Aspect,
			Path:        spec.Aspect,
			SARIFSuffix: spec.SARIFSuffix,
			BuildFlags:  spec.BuildFlags,
		})
	}

	entry.lint, entry.lintErr = b.inner.RunAnalysis(ctx, lintConfig(plan, all))
	if len(plan.Bridges) == 0 || (entry.lintErr == nil && entry.lint.BuildWarning == nil) {
		return
	}
	entry.lint, entry.lintErr = b.inner.RunAnalysis(ctx, lintConfig(plan, selected))
	entry.soloBridges = true
}

func lintConfig(plan collectevidence.CollectionPlan, aspects []catalog.Aspect) runner.AnalysisConfig {
	return runner.AnalysisConfig{
		Workspace:    plan.Workspace,
		Targets:      plan.Targets,
		Aspects:      aspects,
		BazelConfigs: plan.BazelConfigs,
	}
}

func planKey(workspace string, targets, configs []string) string {
	return strings.Join([]string{workspace, strings.Join(targets, "\x00"), strings.Join(configs, "\x00")}, "\x01")
}
