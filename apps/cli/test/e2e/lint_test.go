//go:build e2e

package e2e_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLint_SkipsCoverage(t *testing.T) {
	cleanWorkspace(t)
	t.Cleanup(func() { cleanWorkspace(t) })

	result := runGavel(t, "lint", "--json", "--project=api-gateway")

	var response struct {
		Projects []struct {
			CoveragePct *float64 `json:"coverage_percent"`
		} `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &response))
	require.Len(t, response.Projects, 1)
	assert.Nil(t, response.Projects[0].CoveragePct, "lint should skip coverage")
}

func TestLint_ServerMode_AutoCreateProject(t *testing.T) {
	cleanWorkspace(t)
	t.Cleanup(func() { cleanWorkspace(t) })

	sf := startServer(t)

	result := runGavel(t, "lint", "--project=api-gateway",
		"--server="+sf.URL, "--token="+sf.Token)

	require.True(t, result.ExitCode == 0 || result.ExitCode == 1,
		"lint should run; stderr: %s", result.Stderr)
	assert.NotContains(t, result.Stderr, "server submission failed",
		"project should be auto-created on server")
}

func TestLint_ServerMode_GracefulFallback(t *testing.T) {
	cleanWorkspace(t)
	t.Cleanup(func() { cleanWorkspace(t) })

	result := runGavel(t, "lint", "--project=api-gateway",
		"--server=http://127.0.0.1:1", "--token=fake")

	assert.True(t, result.ExitCode == 0 || result.ExitCode == 1,
		"should produce a local verdict (0 or 1), not a server error")
	assert.Contains(t, result.Stderr, "server",
		"stderr should warn about server failure")
}

func TestLint_ServerMode_RequireSubmitFails(t *testing.T) {
	cleanWorkspace(t)
	t.Cleanup(func() { cleanWorkspace(t) })

	result := runGavel(t, "lint", "--project=api-gateway",
		"--server=http://127.0.0.1:1", "--token=fake", "--require-submit")

	assert.NotEqual(t, 0, result.ExitCode)
	combined := result.Stdout + result.Stderr
	assert.Contains(t, combined, "submit")
}
