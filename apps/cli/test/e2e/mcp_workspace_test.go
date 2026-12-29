//go:build e2e

package e2e_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"

	gavelmcp "github.com/usegavel/gavel/apps/cli/mcp"
)

func mcpSessionOver(t *testing.T) *mcpsdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	cli := executor.NewWithBinary(gavelBinary(t), "")
	server := gavelmcp.NewServer(cli, "test")
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "e2e", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callTool(t *testing.T, session *mcpsdk.ClientSession, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: name, Arguments: arguments})
	require.NoError(t, err)
	require.NotEmpty(t, result.Content)
	return result.Content[0].(*mcpsdk.TextContent).Text, result.IsError
}

func contentsOf(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found[path] = string(data)
		return nil
	}))
	return found
}

func TestMCP_ValidateAnswersOfTheGavelspaceGivenNotOfTheEnvironmentWorkspace(t *testing.T) {
	other := initializedWorkspace(t)
	given := copiedWorkspace(t)
	require.NoError(t, os.Remove(filepath.Join(given, ".gavel", "gavel.yaml")))
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", other)
	session := mcpSessionOver(t)

	answerOfOther, _ := callTool(t, session, "gavel_validate", map[string]any{"gavelspace": other})
	answerOfGiven, _ := callTool(t, session, "gavel_validate", map[string]any{"gavelspace": given})

	assert.Contains(t, answerOfOther, "Gavel structure is valid")
	assert.NotContains(t, answerOfGiven, "Gavel structure is valid", "the given gavelspace has no declaration")
}

func TestMCP_InitWritesOnlyInTheGavelspaceGiven(t *testing.T) {
	other := copiedWorkspace(t)
	given := copiedWorkspace(t)
	before := contentsOf(t, other)
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", other)
	session := mcpSessionOver(t)

	answer, isError := callTool(t, session, "gavel_init", map[string]any{"gavelspace": given, "from": ".gavel/gavel.yaml"})

	require.False(t, isError, answer)
	assert.Equal(t, before, contentsOf(t, other), "the workspace of the environment must not change")
	assert.FileExists(t, filepath.Join(given, ".gavel", "gavel.bazelrc"))
}
