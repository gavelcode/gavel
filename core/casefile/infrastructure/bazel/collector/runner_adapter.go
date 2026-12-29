package collector

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type BazelRunner struct {
	log *slog.Logger
}

func NewBazelRunner(log *slog.Logger) *BazelRunner {
	if log == nil {
		panic("collector: bazel runner logger must not be nil")
	}
	return &BazelRunner{log: log}
}

func (r *BazelRunner) RunAnalysis(ctx context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	config.Log = r.log
	result, err := runner.RunAnalysis(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel analysis: %w", err)
	}
	return result, nil
}

func (r *BazelRunner) RunBridge(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	config.Log = r.log
	result, err := runner.RunBridge(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel bridge: %w", err)
	}
	return result, nil
}
