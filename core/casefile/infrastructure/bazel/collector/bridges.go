package collector

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type BridgeRunner interface {
	RunBridge(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error)
}

type bridgeBuildError struct{ cause error }

func (e bridgeBuildError) Error() string { return e.cause.Error() }

func (e bridgeBuildError) Unwrap() error { return e.cause }

type BazelBridgeCollector struct {
	runner BridgeRunner
}

func NewBazelBridgeCollector(r BridgeRunner) *BazelBridgeCollector {
	return &BazelBridgeCollector{runner: r}
}

func (c *BazelBridgeCollector) CollectBridge(ctx context.Context, workspace string, targets []string, bridge collectevidence.BridgeSpec, bazelConfigs []string) ([]collectevidence.BridgeFile, error) {
	built, err := c.runner.RunBridge(ctx, runner.BridgeConfig{
		Workspace:    workspace,
		Targets:      targets,
		Aspect:       bridge.Aspect,
		SARIFSuffix:  bridge.SARIFSuffix,
		BuildFlags:   bridge.BuildFlags,
		BazelConfigs: bazelConfigs,
	})
	if err != nil {
		return nil, bridgeBuildError{cause: err}
	}
	scoped, err := inScope(workspace, targets, map[string][]runner.SARIFFile{bridge.Aspect: built.Files})
	if err != nil {
		return nil, err
	}
	if len(built.Files) > 0 && len(scoped[bridge.Aspect]) == 0 {
		return nil, bridgeBuildError{cause: fmt.Errorf("the bridge reported only on packages outside the project or excluded from it, so it analysed nothing here")}
	}
	files := make([]collectevidence.BridgeFile, 0, len(built.Files))
	for _, file := range scoped[bridge.Aspect] {
		files = append(files, collectevidence.BridgeFile{Name: file.Name, Data: file.Data})
	}
	return files, nil
}
