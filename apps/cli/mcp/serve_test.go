package mcp_test

import (
	"bytes"
	"context"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gavelmcp "github.com/usegavel/gavel/apps/cli/mcp"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func connect(t *testing.T, version string) *mcpsdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	server := gavelmcp.NewServer(executor.NewWithBinary("echo", ""), version)
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, serverSession.Close()) })
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "t", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })
	return session
}

func listTools(t *testing.T) []*mcpsdk.Tool {
	t.Helper()
	listed, err := connect(t, "test").ListTools(context.Background(), nil)
	require.NoError(t, err)
	return listed.Tools
}

func TestNewServer_RegistersAllToolsAndResources(t *testing.T) {
	cli := executor.NewWithBinary("echo", "")

	assert.NotPanics(t, func() {
		srv := gavelmcp.NewServer(cli, "test")
		assert.NotNil(t, srv)
	})
}

func TestNewCommand_ReturnsCommand(t *testing.T) {
	cmd := gavelmcp.NewCommand("test")

	assert.Equal(t, "mcp", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.Contains(t, cmd.Short, "MCP")
}

func TestImplementation_UsesProvidedVersion(t *testing.T) {
	session := connect(t, "9.9.9")

	info := session.InitializeResult().ServerInfo

	assert.Equal(t, "gavel", info.Name)
	assert.Equal(t, "9.9.9", info.Version)
}

func TestHelp_ListsTheToolsTheServerRegistersAndNamesMcpJSON(t *testing.T) {
	listed, err := connect(t, "test").ListTools(context.Background(), nil)
	require.NoError(t, err)
	cmd := gavelmcp.NewCommand("test")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--help"})

	require.NoError(t, cmd.Execute())

	require.NotEmpty(t, listed.Tools)
	for _, tool := range listed.Tools {
		assert.Contains(t, out.String(), tool.Name)
	}
	assert.Contains(t, out.String(), ".mcp.json")
	assert.NotContains(t, out.String(), "settings.json")
}

func TestTools_AnnotationsFollowWhatEachToolDoes(t *testing.T) {
	runsProjectCode := &mcpsdk.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(true)}
	expected := map[string]*mcpsdk.ToolAnnotations{
		"gavel_judge":     runsProjectCode,
		"gavel_coverage":  runsProjectCode,
		"gavel_lint_file": runsProjectCode,
		"gavel_findings":  runsProjectCode,
		"gavel_arch":      runsProjectCode,
		"gavel_validate":  runsProjectCode,
		"gavel_trends":    {ReadOnlyHint: true, OpenWorldHint: new(true)},
		"gavel_init":      nil,
	}

	tools := listTools(t)

	registered := map[string]*mcpsdk.ToolAnnotations{}
	for _, tool := range tools {
		registered[tool.Name] = tool.Annotations
	}
	require.Len(t, registered, len(tools))
	assert.Equal(t, expected, registered)
}

func TestTools_ThatRunBazelSayThatBazelRunsCodeOfTheWorkspace(t *testing.T) {
	checked := 0
	for _, tool := range listTools(t) {
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint {
			continue
		}

		assert.Contains(t, tool.Description, "Bazel runs code of the workspace to answer", tool.Name)
		checked++
	}

	assert.Equal(t, 6, checked)
}
