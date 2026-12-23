//go:build e2e

package e2e_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTrends_RequiresServer(t *testing.T) {
	cleanWorkspace(t)

	result := runGavel(t, "trends", "--project=api-gateway")
	assert.NotEqual(t, 0, result.ExitCode)
	assert.Contains(t, result.Stderr+result.Stdout, "server")
}
