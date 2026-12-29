package gavelconfig_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
)

const goType = `!!|map\[|\[\]|DTO|unmarshal|\*?int\b|float64|\bstring\b|gavelconfig|yaml\.`

func TestParse_AValueOfAnotherKindInAnyPlaceIsSaidWithoutGoTypes(t *testing.T) {
	places := []string{
		"name: %s\nprojects: []",
		"name: x\ndefault_branch: %s",
		"name: x\nprojects: %s",
		"name: x\nprojects: [%s]",
		"name: x\nprojects: [{name: %s}]",
		"name: x\nprojects: [{name: a, pattern: '//...', exclude: %s}]",
		"name: x\nprojects: [{name: a, pattern: '//...', tooling: %s}]",
		"name: x\nprojects: [{name: a, pattern: '//...', tooling: {go: %s}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: %s}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {findings: %s}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {findings: {max_error: %s}}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {coverage: %s}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {coverage: {min: %s}}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {new_code_coverage: %s}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {new_code_coverage: {min: %s}}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {architecture_violations: %s}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {architecture_violations: {max: %s}}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {license: %s}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', quality_gate: {license: {forbidden: %s}}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', coverage_options: %s}]",
		"name: x\nprojects: [{name: a, pattern: '//...', coverage_options: {test_size_filters: %s}}]",
		"name: x\nprojects: [{name: a, pattern: '//...', bridges: %s}]",
		"name: x\nprojects: [{name: a, pattern: '//...', bridges: [%s]}]",
		"name: x\nprojects: [{name: a, pattern: '//...', bridges: [{name: %s}]}]",
		"name: x\nprojects: [{name: a, pattern: '//...', bridges: [{build_flags: %s}]}]",
		"name: x\nserver: %s",
		"name: x\nserver: {url: %s}",
		"name: x\nbazel_config: %s",
		"name: x\nbazel_config: [%s]",
	}
	for _, kind := range []string{"[a, b]", "{a: b}", "text", "7", "true"} {
		for _, place := range places {
			document := fmt.Sprintf(place, kind)

			_, err := gavelconfig.Parse([]byte(document))

			if err != nil {
				assert.NotRegexp(t, goType, err.Error(), document)
			}
		}
	}
}

func TestParse_AToolListedTwiceIsReportedUnderTooling(t *testing.T) {
	_, err := gavelconfig.Parse([]byte("name: x\nprojects:\n  - name: a\n    pattern: '//...'\n    tooling:\n      go: [golangci-lint, golangci-lint]\n"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), `tooling: invalid analysis plan: language "go" lists the tool "golangci-lint" more than once`)
	assert.NotContains(t, err.Error(), "bridges[]")
}
