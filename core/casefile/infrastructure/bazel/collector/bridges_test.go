package collector_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

var _ collectevidence.BridgeCollector = (*collector.BazelBridgeCollector)(nil)

const validBridgeDoc = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"todo"}},"results":[
{"ruleId":"todo:found","message":{"text":"TODO"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"app/a.sh"},"region":{"startLine":2}}}]}]}]}`

type fakeBridgeRunner struct {
	results map[string]*runner.BridgeResult
	errs    map[string]error
	configs []runner.BridgeConfig
}

func (f *fakeBridgeRunner) RunBridge(_ context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	f.configs = append(f.configs, config)
	if err := f.errs[config.Aspect]; err != nil {
		return nil, err
	}
	return f.results[config.Aspect], nil
}

func spec(name string) collectevidence.BridgeSpec {
	return collectevidence.BridgeSpec{Name: name, Aspect: "//tools:" + name + ".bzl%" + name, SARIFSuffix: "." + name + ".sarif", BuildFlags: []string{"--f"}}
}

func files(docs ...string) *runner.BridgeResult {
	result := &runner.BridgeResult{}
	for index, doc := range docs {
		result.Files = append(result.Files, runner.SARIFFile{Name: fmt.Sprintf("app/x%d.sarif", index), Data: []byte(doc)})
	}
	return result
}

func TestBridgeCollectorBuildsTheBridgeOverTheProjectTargets(t *testing.T) {
	bridgeRunner := &fakeBridgeRunner{results: map[string]*runner.BridgeResult{"//tools:todo.bzl%todo": files(validBridgeDoc)}}
	c := collector.NewBazelBridgeCollector(bridgeRunner)

	_, err := c.CollectBridge(context.Background(), "/ws", []string{"//app/..."}, spec("todo"), []string{"ci"})

	require.NoError(t, err)
	require.Len(t, bridgeRunner.configs, 1)
	assert.Equal(t, runner.BridgeConfig{
		Workspace: "/ws", Targets: []string{"//app/..."}, Aspect: "//tools:todo.bzl%todo",
		SARIFSuffix: ".todo.sarif", BuildFlags: []string{"--f"}, BazelConfigs: []string{"ci"},
	}, bridgeRunner.configs[0])
}

func TestBridgeCollectorReturnsTheFilesTheBridgeWrote(t *testing.T) {
	bridgeRunner := &fakeBridgeRunner{results: map[string]*runner.BridgeResult{"//tools:todo.bzl%todo": files(validBridgeDoc, "{}")}}
	c := collector.NewBazelBridgeCollector(bridgeRunner)

	run, err := c.CollectBridge(context.Background(), "/ws", []string{"//app/..."}, spec("todo"), nil)

	require.NoError(t, err)
	assert.Equal(t, []collectevidence.BridgeFile{{Name: "app/x0.sarif", Data: []byte(validBridgeDoc)}, {Name: "app/x1.sarif", Data: []byte("{}")}}, run.Files)
}

func TestBridgeCollectorReturnsTheBuildErrorAsItIs(t *testing.T) {
	boom := errors.New("bazel build failed: boom")
	c := collector.NewBazelBridgeCollector(&fakeBridgeRunner{errs: map[string]error{"//tools:todo.bzl%todo": boom}})

	_, err := c.CollectBridge(context.Background(), "/ws", []string{"//app/..."}, spec("todo"), nil)

	require.ErrorIs(t, err, boom)
	assert.Equal(t, boom.Error(), err.Error(), "the reason of the failed bridge is what the runner said")
}

func TestBridgeCollectorLeavesOutTheFilesOfWhatTheProjectExcludes(t *testing.T) {
	workspace := packagesWithBuildFiles(t, "payments/app", "payments/gen")
	built := &runner.BridgeResult{Files: []runner.SARIFFile{
		{Name: "payments/app/app.todo.sarif", Data: []byte(validBridgeDoc)},
		{Name: "payments/gen/gen.todo.sarif", Data: []byte("{}")},
	}}
	c := collector.NewBazelBridgeCollector(&fakeBridgeRunner{results: map[string]*runner.BridgeResult{"//tools:todo.bzl%todo": built}})

	run, err := c.CollectBridge(context.Background(), workspace, []string{"//payments/...", "-//payments/gen/..."}, spec("todo"), nil)

	require.NoError(t, err)
	assert.Equal(t, []collectevidence.BridgeFile{{Name: "payments/app/app.todo.sarif", Data: []byte(validBridgeDoc), Package: "payments/app"}}, run.Files)
}

func TestBridgeCollectorGivesTheSameFilesWhenTheBridgeIsBuiltWithTheCatalog(t *testing.T) {
	workspace := packagesWithBuildFiles(t, "payments/app", "payments/gen")
	every := []runner.SARIFFile{
		{Name: "payments/app/app.todo.sarif", Data: []byte(validBridgeDoc)},
		{Name: "payments/gen/gen.todo.sarif", Data: []byte("{}")},
	}
	targets := []string{"//payments/...", "-//payments/gen/..."}
	plan := collectevidence.CollectionPlan{Workspace: workspace, Targets: targets, Bridges: []collectevidence.BridgeSpec{spec("todo")}}
	inner := &scriptedRunner{
		analysisResult: []*runner.AnalysisResult{{SARIFFiles: map[string][]runner.SARIFFile{"bridge:" + spec("todo").Aspect: every}}},
		bridgeResult:   &runner.BridgeResult{Files: every},
	}
	together := collector.NewBatchRunner(inner)
	defer together.Begin(plan)()

	fromTogether, err := collector.NewBazelBridgeCollector(together).CollectBridge(context.Background(), workspace, targets, spec("todo"), nil)
	require.NoError(t, err)
	fromAlone, err := collector.NewBazelBridgeCollector(&scriptedRunner{bridgeResult: &runner.BridgeResult{Files: every}}).CollectBridge(context.Background(), workspace, targets, spec("todo"), nil)
	require.NoError(t, err)

	assert.Equal(t, fromAlone, fromTogether)
	assert.Len(t, fromTogether.Files, 1)
}

func TestBridgeCollectorAnswersNothingHereWhenTheBuildProducedNoSubmissions(t *testing.T) {
	c := collector.NewBazelBridgeCollector(&fakeBridgeRunner{errs: map[string]error{"//tools:todo.bzl%todo": fmt.Errorf("bridge: %w", runner.NoBridgeSubmissionsError(".todo.sarif"))}})

	run, err := c.CollectBridge(context.Background(), "/ws", []string{"//app:a"}, spec("todo"), nil)

	require.NoError(t, err)
	assert.Empty(t, run.Files)
	assert.Contains(t, run.NothingHere, `no SARIF files ending in ".todo.sarif"`)
}

func TestBridgeCollectorAnswersNothingHereWhenAllItsFilesAreOutOfTheScope(t *testing.T) {
	workspace := packagesWithBuildFiles(t, "payments/app", "payments/gen")
	built := &runner.BridgeResult{Files: []runner.SARIFFile{{Name: "payments/gen/gen.todo.sarif", Data: []byte(validBridgeDoc)}}}
	c := collector.NewBazelBridgeCollector(&fakeBridgeRunner{results: map[string]*runner.BridgeResult{"//tools:todo.bzl%todo": built}})

	run, err := c.CollectBridge(context.Background(), workspace, []string{"//payments/...", "-//payments/gen/..."}, spec("todo"), nil)

	require.NoError(t, err)
	assert.Empty(t, run.Files)
	assert.Contains(t, run.NothingHere, "outside the project")
	assert.Contains(t, run.NothingHere, "analysed nothing")
}

func TestBridgeCollectorSaysInWhichPackageEachFileIs(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "app"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "app", "BUILD"), nil, 0o600))
	reported := &runner.BridgeResult{Files: []runner.SARIFFile{{Name: "app/x.sarif", Data: []byte(validBridgeDoc)}}}
	c := collector.NewBazelBridgeCollector(&fakeBridgeRunner{results: map[string]*runner.BridgeResult{"//tools:todo.bzl%todo": reported}})

	run, err := c.CollectBridge(context.Background(), workspace, []string{"//app/..."}, spec("todo"), nil)

	require.NoError(t, err)
	assert.Equal(t, []collectevidence.BridgeFile{{Name: "app/x.sarif", Data: []byte(validBridgeDoc), Package: "app"}}, run.Files)
}
