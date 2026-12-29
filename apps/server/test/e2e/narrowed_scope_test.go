//go:build e2e

package e2e_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type judgedOverAScope struct {
	Verdict         string   `json:"verdict"`
	CoveragePercent *float64 `json:"coverage_percent"`
	Delta           *struct {
		CoverageDelta       *float64 `json:"coverage_delta"`
		CoverageNotCompared string   `json:"coverage_not_compared"`
		NewViolationsCount  int      `json:"new_violations_count"`
	} `json:"delta"`
	Rulings []struct {
		Subtype string `json:"subtype"`
		Passed  bool   `json:"passed"`
		Detail  string `json:"detail"`
	} `json:"rulings"`
}

func judgedOver(t *testing.T, workspace, commit string, withServer []string) judgedOverAScope {
	t.Helper()
	args := append([]string{"judge", "--project=api-gateway", "--json", "--branch=main", "--commit=" + commit}, withServer...)
	stdout, stderr, exitCode := runGavel(t, workspace, args...)
	require.True(t, exitCode == 0 || exitCode == 1, "stdout: %s\nstderr: %s", stdout, stderr)
	var parsed struct {
		Projects []judgedOverAScope `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout: %s", stdout)
	require.Len(t, parsed.Projects, 1)
	return parsed.Projects[0]
}

func TestServer_NarrowingThePatternAndWideningItAgainInventsNoChangeOfCoverage(t *testing.T) {
	srv := startRealServer(t)
	token := issueToken(t, srv.URL)
	workspace := copiedExample(t)
	declaration := filepath.Join(workspace, ".gavel", "gavel.yaml")
	replaceInFile(t, declaration, "max_error: 0", "max_error: 100000")
	replaceInFile(t, declaration, "min: 90", "min: 0\n            min_delta: 0")
	replaceInFile(t, declaration, "max: 0", "max: 100000")
	withServer := []string{"--server=" + srv.URL, "--token=" + token}

	wide := judgedOver(t, workspace, "wide1", withServer)
	require.NotNil(t, wide.CoveragePercent)
	replaceInFile(t, declaration, "pattern: //...", "pattern: //internal/domain/order/...")
	narrow := judgedOver(t, workspace, "narrow1", withServer)
	replaceInFile(t, declaration, "pattern: //internal/domain/order/...", "pattern: //...")
	widened := judgedOver(t, workspace, "wide2", withServer)

	require.NotNil(t, narrow.CoveragePercent)
	assert.NotEqual(t, *wide.CoveragePercent, *narrow.CoveragePercent, "the narrow run must measure other lines for this test to mean anything")
	require.NotNil(t, narrow.Delta)
	assert.Nil(t, narrow.Delta.CoverageDelta, "the baseline measured another scope: there is no change to say")
	assert.NotEmpty(t, narrow.Delta.CoverageNotCompared)
	assert.Equal(t, "pass", widened.Verdict, "%+v", widened.Rulings)
	require.NotNil(t, widened.Delta)
	assert.Nil(t, widened.Delta.CoverageDelta)
	assert.Zero(t, widened.Delta.NewViolationsCount, "no violation is new in the code that was already judged")
}
