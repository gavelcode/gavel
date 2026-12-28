package collector_test

import (
	"context"
	"errors"
	"fmt"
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
		result.Files = append(result.Files, runner.SARIFFile{Name: fmt.Sprintf("pkg%d/x.sarif", index), Data: []byte(doc)})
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

	got, err := c.CollectBridge(context.Background(), "/ws", []string{"//app/..."}, spec("todo"), nil)

	require.NoError(t, err)
	assert.Equal(t, []collectevidence.BridgeFile{{Name: "pkg0/x.sarif", Data: []byte(validBridgeDoc)}, {Name: "pkg1/x.sarif", Data: []byte("{}")}}, got)
}

func TestBridgeCollectorReturnsTheBuildErrorAsItIs(t *testing.T) {
	boom := errors.New("bazel build failed: boom")
	c := collector.NewBazelBridgeCollector(&fakeBridgeRunner{errs: map[string]error{"//tools:todo.bzl%todo": boom}})

	_, err := c.CollectBridge(context.Background(), "/ws", []string{"//app/..."}, spec("todo"), nil)

	require.ErrorIs(t, err, boom)
	assert.Equal(t, boom.Error(), err.Error(), "the reason of the failed bridge is what the runner said")
}
