package collector

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type VitestCoverageCollector struct {
	log *slog.Logger
}

func NewVitestCoverageCollector(log *slog.Logger) *VitestCoverageCollector {
	return &VitestCoverageCollector{log: log}
}

func (c *VitestCoverageCollector) CollectCoverage(ctx context.Context, workspace string, targets []string, _ []string, _ []string, _ collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	if len(targets) == 0 {
		return collectevidence.CoverageResult{}, nil
	}
	data, err := runner.RunJSCoverage(ctx, workspace, targets[0], c.log)
	if err != nil {
		return collectevidence.CoverageResult{Data: data}, fmt.Errorf("vitest coverage: %w", err)
	}
	return collectevidence.CoverageResult{Data: data}, nil
}
