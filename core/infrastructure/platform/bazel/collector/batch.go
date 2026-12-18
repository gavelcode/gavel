package collector

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/usegavel/gavel/core/application/casefile/collectevidence"
	"github.com/usegavel/gavel/core/infrastructure/platform/bazel/catalog"
	"github.com/usegavel/gavel/core/infrastructure/platform/bazel/moduledeps"
	"github.com/usegavel/gavel/core/infrastructure/platform/bazel/runner"
)

const bridgeAspectPrefix = "bridge:"

type Runner interface {
	AnalysisRunner
	BridgeRunner
}

// BatchRunner serves every collector of one announced run from a single
// combined bazel coverage invocation, so alternating build and coverage
// invocations stop invalidating Bazel's analysis cache. Anything not announced
// goes straight to the inner runner.
type BatchRunner struct {
	inner Runner

	mu    sync.Mutex
	plans map[string]*batchPlan
}

type batchPlan struct {
	plan collectevidence.CollectionPlan

	once        sync.Once
	result      *runner.AnalysisResult
	err         error
	soloBridges bool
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
		return b.inner.RunAnalysis(ctx, config)
	}
	combined, err := b.combined(ctx, entry)
	if err != nil {
		return nil, err
	}
	served := &runner.AnalysisResult{
		SARIFFiles:   make(map[string][]runner.SARIFFile),
		BuildWarning: combined.BuildWarning,
	}
	for _, aspect := range config.Aspects {
		if files, ok := combined.SARIFFiles[aspect.Name]; ok {
			served.SARIFFiles[aspect.Name] = files
		}
	}
	if config.IncludeCoverage {
		served.CoverageData = combined.CoverageData
		served.CoverageWarning = combined.CoverageWarning
		served.Tests = combined.Tests
	}
	return served, nil
}

func (b *BatchRunner) RunBridge(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	entry := b.lookup(config.Workspace, config.Targets, config.BazelConfigs)
	if entry == nil || !slices.ContainsFunc(entry.plan.Bridges, func(spec collectevidence.BridgeSpec) bool { return spec.Aspect == config.Aspect }) {
		return b.inner.RunBridge(ctx, config)
	}
	combined, err := b.combined(ctx, entry)
	if entry.soloBridges {
		return b.inner.RunBridge(ctx, config)
	}
	if err != nil {
		return nil, err
	}
	if combined.BuildWarning != nil {
		return nil, fmt.Errorf("bazel build failed (%v)", combined.BuildWarning)
	}
	files := combined.SARIFFiles[bridgeAspectPrefix+config.Aspect]
	if len(files) == 0 {
		return nil, runner.NoBridgeSubmissionsError(config.SARIFSuffix)
	}
	return &runner.BridgeResult{Files: files}, nil
}

func (b *BatchRunner) lookup(workspace string, targets, configs []string) *batchPlan {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.plans[planKey(workspace, targets, configs)]
}

func (b *BatchRunner) combined(ctx context.Context, entry *batchPlan) (*runner.AnalysisResult, error) {
	entry.once.Do(func() { b.runCombined(ctx, entry) })
	return entry.result, entry.err
}

func (b *BatchRunner) runCombined(ctx context.Context, entry *batchPlan) {
	plan := entry.plan
	selected, err := catalog.SelectedAspects(plan.ToolSelection, moduledeps.Detect(plan.Workspace))
	if err != nil {
		entry.err = err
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

	entry.result, entry.err = b.inner.RunAnalysis(ctx, combinedConfig(plan, all))
	if entry.err == nil || len(plan.Bridges) == 0 {
		return
	}
	entry.result, entry.err = b.inner.RunAnalysis(ctx, combinedConfig(plan, selected))
	entry.soloBridges = true
}

func combinedConfig(plan collectevidence.CollectionPlan, aspects []catalog.Aspect) runner.AnalysisConfig {
	return runner.AnalysisConfig{
		Workspace:       plan.Workspace,
		Targets:         plan.Targets,
		Aspects:         aspects,
		IncludeCoverage: true,
		BazelConfigs:    plan.BazelConfigs,
	}
}

func planKey(workspace string, targets, configs []string) string {
	return strings.Join([]string{workspace, strings.Join(targets, "\x00"), strings.Join(configs, "\x00")}, "\x01")
}
