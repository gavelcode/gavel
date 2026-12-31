package collector

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcecode"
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

func (c *BazelBridgeCollector) CollectBridge(ctx context.Context, workspace string, targets []string, bridge collectevidence.BridgeSpec, bazelConfigs []string) (collectevidence.BridgeRun, error) {
	built, err := c.runner.RunBridge(ctx, runner.BridgeConfig{
		Workspace:    workspace,
		Targets:      targets,
		Aspect:       bridge.Aspect,
		SARIFSuffix:  bridge.SARIFSuffix,
		BuildFlags:   bridge.BuildFlags,
		BazelConfigs: bazelConfigs,
	})
	if runner.IsNoBridgeSubmissions(err) {
		return collectevidence.BridgeRun{NothingHere: err.Error()}, nil
	}
	if err != nil {
		return collectevidence.BridgeRun{}, bridgeBuildError{cause: err}
	}
	scoped, err := inScope(workspace, targets, map[string][]runner.SARIFFile{bridge.Aspect: built.Files})
	if err != nil {
		return collectevidence.BridgeRun{}, err
	}
	if len(built.Files) > 0 && len(scoped[bridge.Aspect]) == 0 {
		return collectevidence.BridgeRun{NothingHere: "the bridge reported only on packages outside the project or excluded from it, so it analysed nothing here"}, nil
	}
	files := make([]collectevidence.BridgeFile, 0, len(built.Files))
	for _, file := range scoped[bridge.Aspect] {
		pkg, _ := sourcecode.NewReader().PackageOf(workspace, file.Name)
		files = append(files, collectevidence.BridgeFile{Name: file.Name, Data: file.Data, Package: pkg})
	}
	return collectevidence.BridgeRun{Files: files}, nil
}
