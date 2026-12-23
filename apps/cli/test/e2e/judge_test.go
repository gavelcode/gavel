//go:build e2e

package e2e_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJudge_LocalMode(t *testing.T) {
	cleanWorkspace(t)
	t.Cleanup(func() { cleanWorkspace(t) })

	result := runGavel(t, "judge", "--json", "--project=api-gateway")

	assert.Equal(t, 1, result.ExitCode, "gate should fail (findings > 0, coverage < 90%%)")

	var response struct {
		Projects []struct {
			Name          string   `json:"name"`
			Verdict       string   `json:"verdict"`
			FindingsCount int      `json:"findings_count"`
			CoveragePct   *float64 `json:"coverage_percent"`
		} `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &response), "stdout must be valid JSON")
	require.Len(t, response.Projects, 1)

	proj := response.Projects[0]

	t.Run("verdict", func(t *testing.T) {
		assert.Equal(t, "fail", proj.Verdict)
	})

	t.Run("project_name", func(t *testing.T) {
		assert.Equal(t, "api-gateway", proj.Name)
	})

	t.Run("findings", func(t *testing.T) {
		assert.Greater(t, proj.FindingsCount, 0)
	})

	t.Run("coverage", func(t *testing.T) {
		require.NotNil(t, proj.CoveragePct)
		assert.Greater(t, *proj.CoveragePct, 0.0)
	})

	t.Run("baseline_persisted", func(t *testing.T) {
		baselinePath := filepath.Join(examplesGoRepo(t), ".gavel", "baseline", "api-gateway", "findings")
		data, err := os.ReadFile(baselinePath)
		require.NoError(t, err, "baseline findings file should exist after judge")
		assert.Greater(t, len(data), 0, "baseline should contain fingerprints")
	})

}

func TestJudge_RejectsQuickFlag(t *testing.T) {
	result := runGavel(t, "judge", "--quick", "--project=api-gateway")

	assert.NotEqual(t, 0, result.ExitCode)
	assert.Contains(t, result.Stderr, "unknown flag: --quick")
}

func TestJudge_RejectsAffectedFlag(t *testing.T) {
	result := runGavel(t, "judge", "--affected", "--project=api-gateway")

	assert.NotEqual(t, 0, result.ExitCode)
	assert.Contains(t, result.Stderr, "unknown flag: --affected")
}
