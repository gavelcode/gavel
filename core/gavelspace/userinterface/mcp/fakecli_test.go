package mcp_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	gavelmcp "github.com/usegavel/gavel/core/gavelspace/userinterface/mcp"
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

func fakeCLI(t *testing.T, jsonOutput string) *executor.CLI {
	t.Helper()
	return fakeCLIWithExitCode(t, jsonOutput, 0)
}

func failingCLI(t *testing.T) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "failing-gavel")
	content := "#!/bin/sh\necho 'command failed' >&2\nexit 1\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}

func echoingCLI(t *testing.T) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "echo-gavel")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\"\n"), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}

func sessionOver(t *testing.T, cli *executor.CLI) *sdk.ClientSession {
	t.Helper()
	server := sdk.NewServer(&sdk.Implementation{Name: "gavel", Version: "test"}, nil)
	gavelmcp.RegisterConfig(server, cli)
	gavelmcp.RegisterProjects(server, cli)
	gavelmcp.RegisterInit(server, cli)
	gavelmcp.RegisterValidate(server, cli)
	serverSide, clientSide := sdk.NewInMemoryTransports()
	ctx := context.Background()
	connected, err := server.Connect(ctx, serverSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, connected.Close()) })
	session, err := sdk.NewClient(&sdk.Implementation{Name: "client", Version: "test"}, nil).Connect(ctx, clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })
	return session
}

func read(t *testing.T, cli *executor.CLI, uri string) (*sdk.ReadResourceResult, error) {
	t.Helper()
	result, err := sessionOver(t, cli).ReadResource(context.Background(), &sdk.ReadResourceParams{URI: uri})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", uri, err)
	}
	return result, nil
}

func call(t *testing.T, cli *executor.CLI, tool string, arguments map[string]any) (text string, isError bool) {
	t.Helper()
	result, err := sessionOver(t, cli).CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: arguments})
	require.NoError(t, err)
	require.Len(t, result.Content, 1)
	content, ok := result.Content[0].(*sdk.TextContent)
	require.True(t, ok)
	return content.Text, result.IsError
}
