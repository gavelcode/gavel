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

	if !hasTypeScript(languages) || c.fallback == nil || measuresAScriptFile(primary.Data) {
		return primary, nil
	}

	fallback, fallbackErr := c.fallback.CollectCoverage(ctx, workspace, targets, languages, bazelConfigs, options)
	if fallbackErr != nil {
		if ctx.Err() != nil {
			return collectevidence.CoverageResult{}, fmt.Errorf("fallback coverage: %w", fallbackErr)
		}
		return primary, nil
	}

	tests := primary.Tests.Worst(fallback.Tests)
	if fallback.Data == nil {
		primary.Tests = tests
		if primary.Warning == collectevidence.CoverageWarningNone && degrades(fallback.Tests) {
			primary.Warning = fallback.Warning
		}
		return primary, nil
	}
	if !hasUsefulCoverage(primary.Data) {
		fallback.Tests = tests
		return fallback, nil
	}
	warning := primary.Warning
	if warning == collectevidence.CoverageWarningNone {
		warning = fallback.Warning
	}
	return collectevidence.CoverageResult{Data: joined(primary.Data, fallback.Data), Warning: warning, Tests: tests}, nil
}

func degrades(outcome collectevidence.TestOutcome) bool {
	return outcome == collectevidence.TestsFailed || outcome == collectevidence.TestsIncomplete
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

var scriptExtensions = []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs"}

func measuresAScriptFile(data []byte) bool {
	script := false
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "SF:"):
			script = isScriptFile(strings.TrimPrefix(line, "SF:"))
		case script && strings.HasPrefix(line, "DA:"):
			return true
		}
	}
	return false
}

func isScriptFile(path string) bool {
	for _, extension := range scriptExtensions {
		if strings.HasSuffix(strings.TrimSpace(path), extension) {
			return true
		}
	}
	return false
}

func joined(first, second []byte) []byte {
	together := append([]byte(nil), first...)
	if len(together) > 0 && together[len(together)-1] != '\n' {
		together = append(together, '\n')
	}
	return append(together, second...)
}
