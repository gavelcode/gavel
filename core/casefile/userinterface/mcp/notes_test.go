package mcp_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/judgeworkspacetest"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
	"github.com/usegavel/gavel/core/casefile/userinterface/mcp"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func answering(t *testing.T, document string) *sdk.ClientSession {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-gavel")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ncat <<'ENDJSON'\n"+document+"\nENDJSON\nexit 1\n"), 0o755))
	cli := executor.NewWithBinary(script, dir)

	server := sdk.NewServer(&sdk.Implementation{Name: "gavel", Version: "test"}, nil)
	mcp.RegisterJudge(server, cli)
	mcp.RegisterFindings(server, cli)
	mcp.RegisterLintFile(server, cli)
	mcp.RegisterArch(server, cli)
	mcp.RegisterCoverage(server, cli)
	mcp.RegisterTrends(server, cli)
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

func said(t *testing.T, session *sdk.ClientSession, tool string, arguments map[string]any) string {
	t.Helper()
	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: arguments})
	require.NoError(t, err)
	require.NotEmpty(t, result.Content)
	text, ok := result.Content[0].(*sdk.TextContent)
	require.True(t, ok)
	require.False(t, result.IsError, text.Text)
	return text.Text
}

func TestEveryToolAnswersWithEveryNoteOfEveryProjectItSpeaksAbout(t *testing.T) {
	projects := judgeworkspacetest.ProjectsWithEveryNote(t)
	var document bytes.Buffer
	require.NoError(t, outputjson.Write(&document, projects, nil))
	session := answering(t, document.String())
	cases := map[string]struct {
		tool      string
		arguments map[string]any
	}{
		"judge":    {"gavel_judge", nil},
		"findings": {"gavel_findings", nil},
		"findings of a rule that matches nothing": {"gavel_findings", map[string]any{"rule": "unused"}},
		"findings with the accepted":              {"gavel_findings", map[string]any{"include_accepted": true}},
		"lint file":                               {"gavel_lint_file", map[string]any{"file": "a.go"}},
		"arch":                                    {"gavel_arch", nil},
		"coverage":                                {"gavel_coverage", nil},
		"coverage diff":                           {"gavel_coverage", map[string]any{"diff": true}},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			got := said(t, session, each.tool, each.arguments)

			for _, text := range judgeworkspacetest.EveryNoteText(projects) {
				assert.Contains(t, got, text)
			}
		})
	}
}
