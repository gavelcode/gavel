package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func fakeCLIWithExitCode(t *testing.T, jsonOutput string, exitCode int) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "fake-gavel")
	content := "#!/bin/sh\ncat <<'ENDJSON'\n" + jsonOutput + "\nENDJSON\nexit " + fmt.Sprintf("%d", exitCode) + "\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}
