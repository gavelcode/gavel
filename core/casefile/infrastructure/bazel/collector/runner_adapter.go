package collector

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type BazelRunner struct {
	bazel *runner.Bazel
	log   *slog.Logger
}

func NewBazelRunner(bazel *runner.Bazel, log *slog.Logger) *BazelRunner {
	if bazel == nil {
		panic("collector: bazel must not be nil")
	}
	if log == nil {
		panic("collector: bazel runner logger must not be nil")
	}
	return &BazelRunner{bazel: bazel, log: log}
}

func (r *BazelRunner) RunAnalysis(ctx context.Context, config runner.AnalysisConfig) (*runner.AnalysisResult, error) {
	config.Log = r.log
	result, err := r.bazel.RunAnalysis(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel analysis: %w", err)
	}
	return result, nil
}

func (r *BazelRunner) RunBridge(ctx context.Context, config runner.BridgeConfig) (*runner.BridgeResult, error) {
	config.Log = r.log
	result, err := r.bazel.RunBridge(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("bazel bridge: %w", err)
	}
	return result, nil
}
