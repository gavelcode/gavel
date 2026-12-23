package composite

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
)

type CoverageCollector struct {
	primary  collectevidence.CoverageCollector
	fallback collectevidence.CoverageCollector
}

func NewCoverageCollector(primary, fallback collectevidence.CoverageCollector) *CoverageCollector {
	return &CoverageCollector{primary: primary, fallback: fallback}
}

func (c *CoverageCollector) CollectCoverage(ctx context.Context, workspace string, targets []string, languages []string, bazelConfigs []string, options collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	primary, err := c.primary.CollectCoverage(ctx, workspace, targets, languages, bazelConfigs, options)
	if err != nil {
		return collectevidence.CoverageResult{}, fmt.Errorf("primary coverage: %w", err)
	}

	if hasUsefulCoverage(primary.Data) {
		return primary, nil
	}

	if !hasTypeScript(languages) || c.fallback == nil {
		return primary, nil
	}

	fallback, fallbackErr := c.fallback.CollectCoverage(ctx, workspace, targets, languages, bazelConfigs, options)
	if fallbackErr == nil && fallback.Data != nil {
		fallback.Tests = primary.Tests
		return fallback, nil
	}
	return primary, nil
}

func hasUsefulCoverage(data []byte) bool {
	if data == nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "DA:") {
			return true
		}
	}
	return false
}

func hasTypeScript(languages []string) bool {
	for _, l := range languages {
		if l == "typescript" {
			return true
		}
	}
	return false
}
