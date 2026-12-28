package collector_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

const (
	lintAspect = "go_golangci_lint_submission_aspect"
	archAspect = "go_archtest_submission_aspect"
)

type scriptedRunner struct {
	mu             sync.Mutex
	analysisCalls  []runner.AnalysisConfig
	bridgeCalls    []runner.BridgeConfig
	analysisResult []*runner.AnalysisResult
	coverageResult *runner.AnalysisResult
	coverageErr    error
	lintCalls      int
	analysisErrs   []error
	bridgeResult   *runner.BridgeResult
	bridgeErr      error
	bridgeErrs     map[string]error
}

func (s *scriptedRunner) RunAnalysis(_ context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.analysisCalls = append(s.analysisCalls, config)
	if config.IncludeCoverage {
		if s.coverageResult == nil && s.coverageErr == nil {
			return &runner.AnalysisResult{}, nil
		}
		return s.coverageResult, s.coverageErr
	}
	call := s.lintCalls
	s.lintCalls++
	if call < len(s.analysisErrs) && s.analysisErrs[call] != nil {
		return nil, s.analysisErrs[call]
	}
	if call < len(s.analysisResult) {
		return s.analysisResult[call], nil
	}
	return &runner.AnalysisResult{}, nil
}

func (s *scriptedRunner) RunBridge(_ context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bridgeCalls = append(s.bridgeCalls, config)
	if err, failing := s.bridgeErrs[config.Aspect]; failing {
		return nil, err
	}
	return s.bridgeResult, s.bridgeErr
}

func todoBridge() collectevidence.BridgeSpec {
	return collectevidence.BridgeSpec{Name: "todo", Aspect: "//tools:todo.bzl%todo", SARIFSuffix: ".todo.sarif", BuildFlags: []string{"--f"}}
}

func batchPlan(workspace string, bridges ...collectevidence.BridgeSpec) collectevidence.CollectionPlan {
	return collectevidence.CollectionPlan{
		Workspace:     workspace,
		Targets:       []string{"//app/...", "-//app/gen/..."},
		ToolSelection: map[string][]string{"go": {"golangci-lint", "archtest"}},
		Bridges:       bridges,
		BazelConfigs:  []string{"ci"},
		Coverage:      collectevidence.CoverageOptions{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//app/..."},
	}
}

func sarifFile(name string) runner.SARIFFile {
	return runner.SARIFFile{Name: name, Data: []byte(name)}
}

func lintResult() *runner.AnalysisResult {
	return &runner.AnalysisResult{
		SARIFFiles: map[string][]runner.SARIFFile{
			lintAspect:           {sarifFile("app/a.golangci.sarif")},
			archAspect:           {sarifFile("app/a.archtest.sarif")},
			"bridge:" + todoSpec: {sarifFile("app/a.todo.sarif")},
		},
	}
}

func coverageResult() *runner.AnalysisResult {
	return &runner.AnalysisResult{
		CoverageData:    []byte("lcov"),
		CoverageWarning: runner.ErrCoverageNoTests,
		Tests:           runner.TestsPassed,
	}
}

const todoSpec = "//tools:todo.bzl%todo"

func analysisConfigFor(workspace string, aspects []catalog.Aspect, coverage bool) runner.AnalysisConfig {
	return runner.AnalysisConfig{
		Workspace:       workspace,
		Targets:         []string{"//app/...", "-//app/gen/..."},
		Aspects:         aspects,
		IncludeCoverage: coverage,
		BazelConfigs:    []string{"ci"},
	}
}

func selectedFor(t *testing.T, workspace string) []catalog.Aspect {
	t.Helper()
	lint, ok := catalog.AspectFor("go", "golangci-lint", catalog.Deps{})
	require.True(t, ok)
	arch, ok := catalog.AspectFor("go", "archtest", catalog.Deps{})
	require.True(t, ok)
	require.Equal(t, lintAspect, lint.Name)
	require.Equal(t, archAspect, arch.Name)
	return []catalog.Aspect{lint, arch}
}

func bridgeConfigFor(workspace string) runner.BridgeConfig {
	spec := todoBridge()
	return runner.BridgeConfig{Workspace: workspace, Targets: []string{"//app/...", "-//app/gen/..."}, Aspect: spec.Aspect, SARIFSuffix: spec.SARIFSuffix, BuildFlags: spec.BuildFlags, BazelConfigs: []string{"ci"}}
}

func TestBatchRunner_ServesLintArchtestAndBridgeFromOneBuildAndCoverageFromOneCoverageRun(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{analysisResult: []*runner.AnalysisResult{lintResult()}, coverageResult: coverageResult()}
	batch := collector.NewBatchRunner(inner)
	end := batch.Begin(batchPlan(workspace, todoBridge()))
	defer end()
	aspects := selectedFor(t, workspace)
	ctx := context.Background()

	lint, err := batch.RunAnalysis(ctx, analysisConfigFor(workspace, aspects[:1], false))
	require.NoError(t, err)
	cov, err := batch.RunAnalysis(ctx, analysisConfigFor(workspace, nil, true))
	require.NoError(t, err)
	arch, err := batch.RunAnalysis(ctx, analysisConfigFor(workspace, aspects[1:], false))
	require.NoError(t, err)
	bridge, err := batch.RunBridge(ctx, bridgeConfigFor(workspace))
	require.NoError(t, err)

	require.Len(t, inner.analysisCalls, 2)
	assert.Empty(t, inner.bridgeCalls)
	call := inner.analysisCalls[0]
	assert.False(t, call.IncludeCoverage)
	assert.Equal(t, []string{"//app/...", "-//app/gen/..."}, call.Targets)
	assert.Equal(t, []string{"ci"}, call.BazelConfigs)
	require.Len(t, call.Aspects, 3)
	assert.Equal(t, lintAspect, call.Aspects[0].Name)
	assert.Equal(t, archAspect, call.Aspects[1].Name)
	assert.Equal(t, "bridge:"+todoSpec, call.Aspects[2].Name)
	assert.Equal(t, todoSpec, call.Aspects[2].Path)
	assert.Equal(t, ".todo.sarif", call.Aspects[2].SARIFSuffix)
	assert.Equal(t, []string{"--f"}, call.Aspects[2].BuildFlags)
	coverageCall := inner.analysisCalls[1]
	assert.True(t, coverageCall.IncludeCoverage)
	assert.Empty(t, coverageCall.Aspects)
	assert.Equal(t, call.Targets, coverageCall.Targets)
	assert.Equal(t, call.BazelConfigs, coverageCall.BazelConfigs)
	assert.Equal(t, "small,large", coverageCall.TestSizeFilters)
	assert.Equal(t, "-slow", coverageCall.TestTagFilters)
	assert.Equal(t, "//app/...", coverageCall.InstrumentationFilter)
	assert.Empty(t, call.TestSizeFilters)
	assert.Empty(t, call.TestTagFilters)
	assert.Empty(t, call.InstrumentationFilter)

	assert.Equal(t, map[string][]runner.SARIFFile{lintAspect: {sarifFile("app/a.golangci.sarif")}}, lint.SARIFFiles)
	assert.Nil(t, lint.CoverageData)
	require.NoError(t, lint.CoverageWarning)
	assert.Equal(t, runner.TestsNotRun, lint.Tests)

	assert.Equal(t, []byte("lcov"), cov.CoverageData)
	require.ErrorIs(t, cov.CoverageWarning, runner.ErrCoverageNoTests)
	assert.Equal(t, runner.TestsPassed, cov.Tests)
	assert.Empty(t, cov.SARIFFiles)

	assert.Equal(t, map[string][]runner.SARIFFile{archAspect: {sarifFile("app/a.archtest.sarif")}}, arch.SARIFFiles)
	assert.Equal(t, []runner.SARIFFile{sarifFile("app/a.todo.sarif")}, bridge.Files)
}

func TestBatchRunner_CoverageOnlyRequestDoesNotRunLint(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{coverageResult: coverageResult()}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace, todoBridge()))()

	_, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, nil, true))

	require.NoError(t, err)
	require.Len(t, inner.analysisCalls, 1)
	assert.True(t, inner.analysisCalls[0].IncludeCoverage)
}

func TestBatchRunner_AspectOnlyRequestDoesNotRunCoverage(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{analysisResult: []*runner.AnalysisResult{lintResult()}}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace))()

	_, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, selectedFor(t, workspace)[:1], false))

	require.NoError(t, err)
	require.Len(t, inner.analysisCalls, 1)
	assert.False(t, inner.analysisCalls[0].IncludeCoverage)
}

func TestBatchRunner_RequestNeedingBothRunsLintThenCoverage(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{analysisResult: []*runner.AnalysisResult{lintResult()}, coverageResult: coverageResult()}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace))()

	served, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, selectedFor(t, workspace)[:1], true))

	require.NoError(t, err)
	require.Len(t, inner.analysisCalls, 2)
	assert.False(t, inner.analysisCalls[0].IncludeCoverage)
	assert.True(t, inner.analysisCalls[1].IncludeCoverage)
	assert.Len(t, served.SARIFFiles[lintAspect], 1)
	assert.Equal(t, []byte("lcov"), served.CoverageData)
}

func TestBatchRunner_CoverageRunBuildWarningReachesACoverageOnlyRequest(t *testing.T) {
	workspace := t.TempDir()
	warning := errors.New("bazel build had failures: boom")
	inner := &scriptedRunner{coverageResult: &runner.AnalysisResult{BuildWarning: warning}}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace))()

	served, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, nil, true))

	require.NoError(t, err)
	assert.Equal(t, warning, served.BuildWarning)
}

func TestBatchRunner_PassesThroughWithoutAPlan(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{bridgeResult: &runner.BridgeResult{}}
	batch := collector.NewBatchRunner(inner)

	_, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, nil, true))
	require.NoError(t, err)
	_, err = batch.RunBridge(context.Background(), bridgeConfigFor(workspace))
	require.NoError(t, err)

	require.Len(t, inner.analysisCalls, 1)
	assert.Empty(t, inner.analysisCalls[0].Aspects)
	assert.Len(t, inner.bridgeCalls, 1)
}

func TestBatchRunner_PassesThroughAfterTheEndFunctionRuns(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{}
	batch := collector.NewBatchRunner(inner)
	batch.Begin(batchPlan(workspace))()

	_, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, nil, true))

	require.NoError(t, err)
	require.Len(t, inner.analysisCalls, 1)
	assert.Empty(t, inner.analysisCalls[0].Aspects)
}

func TestBatchRunner_PassesThroughWhenTargetsOrConfigsDiffer(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace))()

	otherTargets := analysisConfigFor(workspace, nil, true)
	otherTargets.Targets = []string{"//other/..."}
	otherConfigs := analysisConfigFor(workspace, nil, true)
	otherConfigs.BazelConfigs = nil
	_, err := batch.RunAnalysis(context.Background(), otherTargets)
	require.NoError(t, err)
	_, err = batch.RunAnalysis(context.Background(), otherConfigs)
	require.NoError(t, err)

	require.Len(t, inner.analysisCalls, 2)
	assert.Equal(t, []string{"//other/..."}, inner.analysisCalls[0].Targets)
	assert.Nil(t, inner.analysisCalls[1].BazelConfigs)
}

func TestBatchRunner_ABridgeThatBreaksTheSharedBuildIsNotChargedToTheCatalog(t *testing.T) {
	workspace := t.TempDir()
	shared := lintResult()
	shared.BuildWarning = errors.New("bazel build had failures: a bridge does not build")
	withoutBridges := lintResult()
	delete(withoutBridges.SARIFFiles, "bridge:"+todoSpec)
	broken := collectevidence.BridgeSpec{Name: "broken", Aspect: "//tools:broken.bzl%broken", SARIFSuffix: ".broken.sarif"}
	inner := &scriptedRunner{
		analysisResult: []*runner.AnalysisResult{shared, withoutBridges},
		bridgeResult:   &runner.BridgeResult{Files: []runner.SARIFFile{sarifFile("app/a.todo.sarif")}},
		bridgeErrs:     map[string]error{broken.Aspect: errors.New("broken does not build")},
	}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace, todoBridge(), broken))()

	lint, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, selectedFor(t, workspace)[:1], false))
	require.NoError(t, err)
	healthy, healthyErr := batch.RunBridge(context.Background(), bridgeConfigFor(workspace))
	_, brokenErr := batch.RunBridge(context.Background(), runner.BridgeConfig{Workspace: workspace, Targets: []string{"//app/...", "-//app/gen/..."}, Aspect: broken.Aspect, SARIFSuffix: broken.SARIFSuffix, BazelConfigs: []string{"ci"}})

	require.Len(t, inner.analysisCalls, 2)
	assert.Len(t, inner.analysisCalls[0].Aspects, 4)
	assert.Len(t, inner.analysisCalls[1].Aspects, 2, "the catalog is built again without the bridges")
	require.NoError(t, lint.BuildWarning)
	assert.Len(t, lint.SARIFFiles[lintAspect], 1)
	require.NoError(t, healthyErr)
	assert.Len(t, healthy.Files, 1)
	require.Error(t, brokenErr)
	assert.Contains(t, brokenErr.Error(), "broken does not build")
	assert.Len(t, inner.bridgeCalls, 2)
}

func TestBatchRunner_ABuildThatFailsWithoutTheBridgesTooIsTheWarningOfTheCatalog(t *testing.T) {
	workspace := t.TempDir()
	shared := lintResult()
	shared.BuildWarning = errors.New("bazel build had failures: shared")
	withoutBridges := lintResult()
	delete(withoutBridges.SARIFFiles, "bridge:"+todoSpec)
	withoutBridges.BuildWarning = errors.New("bazel build had failures: catalog")
	inner := &scriptedRunner{
		analysisResult: []*runner.AnalysisResult{shared, withoutBridges},
		bridgeResult:   &runner.BridgeResult{Files: []runner.SARIFFile{sarifFile("app/a.todo.sarif")}},
	}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace, todoBridge()))()

	lint, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, selectedFor(t, workspace)[:1], false))

	require.NoError(t, err)
	assert.Equal(t, withoutBridges.BuildWarning, lint.BuildWarning)
}

func TestBatchRunner_ABuildWarningWithoutBridgesInThePlanIsNotRepeated(t *testing.T) {
	workspace := t.TempDir()
	shared := lintResult()
	shared.BuildWarning = errors.New("bazel build had failures")
	inner := &scriptedRunner{analysisResult: []*runner.AnalysisResult{shared}}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace))()

	lint, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, selectedFor(t, workspace)[:1], false))

	require.NoError(t, err)
	assert.Len(t, inner.analysisCalls, 1)
	assert.Equal(t, shared.BuildWarning, lint.BuildWarning)
}

func TestBatchRunner_BridgeWithoutFilesGetsTheNoSubmissionsError(t *testing.T) {
	workspace := t.TempDir()
	result := lintResult()
	delete(result.SARIFFiles, "bridge:"+todoSpec)
	inner := &scriptedRunner{analysisResult: []*runner.AnalysisResult{result}}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace, todoBridge()))()

	_, err := batch.RunBridge(context.Background(), bridgeConfigFor(workspace))

	require.Error(t, err)
	assert.Contains(t, err.Error(), runner.NoBridgeSubmissionsError(".todo.sarif").Error())
}

func TestBatchRunner_LintFailureWithBridgesRetriesWithoutThemAndRunsBridgesAlone(t *testing.T) {
	workspace := t.TempDir()
	retry := lintResult()
	delete(retry.SARIFFiles, "bridge:"+todoSpec)
	inner := &scriptedRunner{
		analysisErrs:   []error{errors.New("bridge bzl does not load")},
		analysisResult: []*runner.AnalysisResult{nil, retry},
		bridgeResult:   &runner.BridgeResult{Files: []runner.SARIFFile{sarifFile("app/a.todo.sarif")}},
	}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace, todoBridge()))()
	aspects := selectedFor(t, workspace)

	lint, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, aspects[:1], false))
	require.NoError(t, err)
	bridge, err := batch.RunBridge(context.Background(), bridgeConfigFor(workspace))
	require.NoError(t, err)

	require.Len(t, inner.analysisCalls, 2)
	assert.Len(t, inner.analysisCalls[0].Aspects, 3)
	require.Len(t, inner.analysisCalls[1].Aspects, 2)
	assert.False(t, inner.analysisCalls[1].IncludeCoverage)
	assert.Len(t, lint.SARIFFiles[lintAspect], 1)
	require.Len(t, inner.bridgeCalls, 1)
	assert.Equal(t, todoSpec, inner.bridgeCalls[0].Aspect)
	assert.Len(t, bridge.Files, 1)
}

func TestBatchRunner_LintFailureWithoutBridgesIsReturnedToEveryLintCaller(t *testing.T) {
	workspace := t.TempDir()
	boom := errors.New("analysis exploded")
	inner := &scriptedRunner{analysisErrs: []error{boom}, coverageResult: coverageResult()}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace))()
	aspects := selectedFor(t, workspace)

	_, firstErr := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, aspects[:1], false))
	_, secondErr := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, aspects[1:], false))
	cov, covErr := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, nil, true))

	require.ErrorIs(t, firstErr, boom)
	require.ErrorIs(t, secondErr, boom)
	require.NoError(t, covErr)
	assert.Equal(t, []byte("lcov"), cov.CoverageData)
	assert.Len(t, inner.analysisCalls, 2)
}

func TestBatchRunner_ConcurrentCallersShareOneLintAndOneCoverageRun(t *testing.T) {
	workspace := t.TempDir()
	inner := &scriptedRunner{analysisResult: []*runner.AnalysisResult{lintResult()}, coverageResult: coverageResult()}
	batch := collector.NewBatchRunner(inner)
	defer batch.Begin(batchPlan(workspace, todoBridge()))()
	aspects := selectedFor(t, workspace)

	var callers sync.WaitGroup
	for range 8 {
		callers.Add(3)
		go func() {
			defer callers.Done()
			_, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, nil, true))
			assert.NoError(t, err)
		}()
		go func() {
			defer callers.Done()
			_, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, aspects[:1], false))
			assert.NoError(t, err)
		}()
		go func() {
			defer callers.Done()
			_, err := batch.RunBridge(context.Background(), bridgeConfigFor(workspace))
			assert.NoError(t, err)
		}()
	}
	callers.Wait()

	assert.Len(t, inner.analysisCalls, 2)
}

func TestBatchRunner_AModuleFileThatCannotBeReadFailsTheLintRunWithoutStartingBazel(t *testing.T) {
	workspace := workspaceWithAnUnreadableModule(t)
	inner := &scriptedRunner{}
	batch := collector.NewBatchRunner(inner)
	end := batch.Begin(batchPlan(workspace))
	defer end()

	_, err := batch.RunAnalysis(context.Background(), analysisConfigFor(workspace, selectedFor(t, workspace)[:1], false))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "module file")
	assert.Empty(t, inner.analysisCalls)
}
