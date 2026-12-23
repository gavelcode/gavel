package collector

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type BazelRunner struct{}

func NewBazelRunner() *BazelRunner { return &BazelRunner{} }

func (r *BazelRunner) RunAnalysis(ctx context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	result, err := runner.RunAnalysis(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel analysis: %w", err)
	}
	return result, nil
}

func (r *BazelRunner) RunBridge(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	result, err := runner.RunBridge(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel bridge: %w", err)
	}
	return result, nil
}
