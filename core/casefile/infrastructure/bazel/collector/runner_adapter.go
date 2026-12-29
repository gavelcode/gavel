package collector

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type BazelRunner struct {
	bazel *runner.Bazel
}

func NewBazelRunner(bazel *runner.Bazel) *BazelRunner {
	if bazel == nil {
		panic("collector: bazel must not be nil")
	}
	return &BazelRunner{bazel: bazel}
}

func (r *BazelRunner) RunAnalysis(ctx context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	result, err := r.bazel.RunAnalysis(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel analysis: %w", err)
	}
	return result, nil
}

func (r *BazelRunner) RunBridge(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	result, err := r.bazel.RunBridge(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel bridge: %w", err)
	}
	return result, nil
}
