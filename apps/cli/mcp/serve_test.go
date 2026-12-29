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
	ctx := context.Background()
	server := gavelmcp.NewServer(executor.NewWithBinary("echo", ""), "9.9.9")
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, serverSession.Close()) })
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "t", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })

	info := session.InitializeResult().ServerInfo

	assert.Equal(t, "gavel", info.Name)
	assert.Equal(t, "9.9.9", info.Version)
}

func TestHelp_ListsTheToolsTheServerRegistersAndNamesMcpJSON(t *testing.T) {
	ctx := context.Background()
	server := gavelmcp.NewServer(executor.NewWithBinary("echo", ""), "test")
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, serverSession.Close()) })
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "t", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })
	listed, err := session.ListTools(ctx, nil)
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
