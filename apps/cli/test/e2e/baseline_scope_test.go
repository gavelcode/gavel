//go:build e2e

package e2e_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type judgedDelta struct {
	CoverageDelta    *float64 `json:"coverage_delta"`
	NewViolations    int      `json:"new_violations_count"`
	FixedViolations  int      `json:"fixed_violations_count"`
	FixedCount       *int     `json:"fixed_count"`
	WhyFixedUnknown  string   `json:"fixed_unknown_because"`
	NewCount         int      `json:"new_count"`
	ExistingCount    int      `json:"existing_count"`
	ViolationsChange int      `json:"violations_delta"`
}

type judgedAgainstBaseline struct {
	Verdict            string         `json:"verdict"`
	AnalysisIncomplete bool           `json:"analysis_incomplete"`
	FindingsCount      int            `json:"findings_count"`
	CoveragePercent    *float64       `json:"coverage_percent"`
	Delta              *judgedDelta   `json:"delta"`
	Rulings            []judgedRuling `json:"rulings"`
}

func judgedWith(t *testing.T, workspace, config, commit string) (judgedAgainstBaseline, gavelResult) {
	t.Helper()
	result := runGavelInDir(t, workspace, "judge", "--config="+config, "--commit="+commit, "--branch=main", "--json")
	var parsed struct {
		Projects []judgedAgainstBaseline `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &parsed), "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	require.Len(t, parsed.Projects, 1)
	return parsed.Projects[0], result
}

func scopedDeclaration(pattern string) string {
	return declaration(`    - name: scoped
      pattern: ` + pattern + `
      tooling:
        go: [golangci-lint, archtest]
      quality_gate:
        findings:
            max_error: 100000
            max_warning: 100000
        coverage:
            min: 0
            min_delta: 0
`)
}

func TestJudge_AnIncompleteAnalysisDoesNotRemoveTheFindingsTheBaselineAccepted(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "scope-incomplete", scopedDeclaration("//internal/..."))
	baselineFindings := filepath.Join(workspace, ".gavel", "baseline", "scoped", "findings")

	_, _ = judgedWith(t, workspace, config, "a1")
	accepted, err := os.ReadFile(baselineFindings)
	require.NoError(t, err)
	require.NotEmpty(t, strings.TrimSpace(string(accepted)), "the first run accepts the findings the example has")

	appendedToFile(t, workspace, "internal/domain/product/product.go", "\nfunc broken( {\n")
	incomplete, incompleteRun := judgedWith(t, workspace, config, "a2")
	afterIncomplete, err := os.ReadFile(baselineFindings)
	require.NoError(t, err)

	assert.True(t, incomplete.AnalysisIncomplete, "stdout: %s", incompleteRun.Stdout)
	assert.Equal(t, string(accepted), string(afterIncomplete), "what the run did not analyse is unknown, not fixed")
	require.NotNil(t, incomplete.Delta)
	assert.Nil(t, incomplete.Delta.FixedCount, "what was fixed is not known, so it is not said to be zero")
	assert.Equal(t, "the analysis is incomplete", incomplete.Delta.WhyFixedUnknown)

	require.NoError(t, os.WriteFile(filepath.Join(workspace, "internal", "domain", "product", "product.go"), mustRead(t, filepath.Join(examplesGoRepo(t), "internal", "domain", "product", "product.go")), 0o644))
	repaired, repairedRun := judgedWith(t, workspace, config, "a3")

	assert.False(t, repaired.AnalysisIncomplete, "stdout: %s", repairedRun.Stdout)
	require.NotNil(t, repaired.Delta)
	assert.Zero(t, repaired.Delta.NewCount, "the findings that came back were accepted before")
	require.NotNil(t, repaired.Delta.FixedCount)
	assert.Zero(t, *repaired.Delta.FixedCount)
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}
