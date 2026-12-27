//go:build e2e

package e2e_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	gavelmcp "github.com/usegavel/gavel/apps/cli/mcp"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func mcpSessionOn(t *testing.T, workspace string) *mcpsdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	server := gavelmcp.NewServer(executor.NewWithBinary(gavelBinary(t), workspace), "e2e")
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, serverSession.Close()) })
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "e2e", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })
	return session
}

func callTool(t *testing.T, session *mcpsdk.ClientSession, name string, arguments map[string]any) (text string, isError bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: name, Arguments: arguments})
	require.NoError(t, err)
	require.NotEmpty(t, result.Content)
	return result.Content[0].(*mcpsdk.TextContent).Text, result.IsError
}

func TestServer_TheMCPSaysWhatCIWillSayWithTheGateAndTheBaselineOfTheServer(t *testing.T) {
	srv := startRealServer(t)
	session := adminSession(t, srv.URL)
	token := createToken(t, srv.URL, session, `["ingest","project_sync"]`)
	workspace := filepath.Join(projectRoot(t), "examples", "go-repo")
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", "")
	t.Setenv("GAVEL_SERVER_URL", srv.URL)
	t.Setenv("GAVEL_TOKEN", token)

	judgedVerdictOf(t, workspace, "--commit=aaa111")
	status, body := sendJSON(t, http.MethodPut, srv.URL+"/api/v1/projects/api-gateway/quality-gate", gateBody(1000000, 0, 1000000), session, "")
	require.Equal(t, 204, status, string(body))
	sent := judgedVerdictOf(t, workspace, "--commit=bbb222")
	require.Equal(t, "pass", sent.Verdict, "the gate of the server accepts what gavel.yaml refuses")

	agent := mcpSessionOn(t, workspace)

	t.Run("gavel_judge gives the verdict of the server and says against what", func(t *testing.T) {
		text, isError := callTool(t, agent, "gavel_judge", map[string]any{"project": "api-gateway"})

		assert.False(t, isError, text)
		assert.Contains(t, text, "api-gateway — PASS")
		assert.Contains(t, text, "Judged with the quality gate and the baseline of "+srv.URL+", the ones CI uses. Nothing was sent.")
		assert.NotContains(t, text, "Fix the findings above")
	})

	t.Run("gavel_lint_file answers the same for every way of writing the path", func(t *testing.T) {
		file := filepath.Join(workspace, "internal", "domain", "order", "money.go")
		var answers []string
		for _, written := range []string{"internal/domain/order/money.go", "./internal/domain/order/money.go", file} {
			text, isError := callTool(t, agent, "gavel_lint_file", map[string]any{"file": written})
			require.False(t, isError, "%s: %s", written, text)
			answers = append(answers, text)
		}

		assert.Equal(t, answers[0], answers[1])
		assert.Equal(t, answers[0], answers[2])
		assert.Contains(t, answers[0], "money.go")
		assert.NotContains(t, answers[0], "No findings in")
	})

	t.Run("gavel_arch counts the accepted violations and lists only the new ones", func(t *testing.T) {
		text, isError := callTool(t, agent, "gavel_arch", map[string]any{"project": "api-gateway"})

		assert.False(t, isError, text)
		assert.Regexp(t, `No new architecture violations \(\d+ already accepted\)`, text)
	})

	t.Run("gavel_lint_file answers, and does not fail, for a file no Bazel target builds", func(t *testing.T) {
		for _, written := range []string{"README.md", "nobuild/a.go", "internal/domain/order/newfile.go"} {
			path := filepath.Join(workspace, written)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte("x\n"), 0o644))
			t.Cleanup(func() { _ = os.RemoveAll(path); _ = os.Remove(filepath.Dir(path)) })

			text, isError := callTool(t, agent, "gavel_lint_file", map[string]any{"file": written})

			assert.False(t, isError, "%s: %s", written, text)
			assert.Equal(t, "no Bazel target builds "+written+": Gavel does not analyse it, and neither does CI. If it is code, add it to a target of its BUILD file and try again", text)
		}
	})

	t.Run("gavel_lint_file keeps the error of a BUILD file that does not load", func(t *testing.T) {
		build := filepath.Join(workspace, "broken", "BUILD.bazel")
		require.NoError(t, os.MkdirAll(filepath.Dir(build), 0o755))
		require.NoError(t, os.WriteFile(build, []byte("x = 1 +\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(workspace, "broken", "b.go"), []byte("x\n"), 0o644))
		t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(workspace, "broken")) })

		text, isError := callTool(t, agent, "gavel_lint_file", map[string]any{"file": "broken/b.go"})

		assert.True(t, isError, text)
		assert.Contains(t, text, "syntax error")
		assert.NotContains(t, text, "no Bazel target builds")
	})

	t.Run("gavel_lint_file refuses a path outside the workspace and one that does not exist", func(t *testing.T) {
		for _, written := range []string{filepath.Join(t.TempDir(), "x.go"), "../x.go", "internal/domain/order/nothing.go"} {
			text, isError := callTool(t, agent, "gavel_lint_file", map[string]any{"file": written})

			assert.True(t, isError, "%s: %s", written, text)
			assert.Contains(t, text, "target file")
		}
	})
}
