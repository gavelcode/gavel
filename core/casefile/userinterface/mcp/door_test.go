package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/userinterface/mcp"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func call(t *testing.T, register func(*sdk.Server, *executor.CLI), cli *executor.CLI, tool string, input any) (string, error) {
	t.Helper()
	arguments := map[string]any{}
	encoded, err := json.Marshal(input)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(encoded, &arguments))

	server := sdk.NewServer(&sdk.Implementation{Name: "gavel", Version: "test"}, nil)
	register(server, cli)
	serverSide, clientSide := sdk.NewInMemoryTransports()
	ctx := context.Background()
	connected, err := server.Connect(ctx, serverSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, connected.Close()) })
	session, err := sdk.NewClient(&sdk.Implementation{Name: "client", Version: "test"}, nil).Connect(ctx, clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })

	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: arguments})
	require.NoError(t, err)
	require.NotEmpty(t, result.Content)
	text, ok := result.Content[0].(*sdk.TextContent)
	require.True(t, ok)
	if result.IsError {
		return "", errors.New(text.Text)
	}
	return text.Text, nil
}

func runJudge(t *testing.T, cli *executor.CLI, input mcp.JudgeInput) (string, error) {
	t.Helper()
	return call(t, mcp.RegisterJudge, cli, "gavel_judge", input)
}

func runFindings(t *testing.T, cli *executor.CLI, input mcp.FindingsInput) (string, error) {
	t.Helper()
	return call(t, mcp.RegisterFindings, cli, "gavel_findings", input)
}

func runLintFile(t *testing.T, cli *executor.CLI, input mcp.LintFileInput) (string, error) {
	t.Helper()
	return call(t, mcp.RegisterLintFile, cli, "gavel_lint_file", input)
}

func runArch(t *testing.T, cli *executor.CLI, input mcp.ArchInput) (string, error) {
	t.Helper()
	return call(t, mcp.RegisterArch, cli, "gavel_arch", input)
}

func runCoverage(t *testing.T, cli *executor.CLI, input mcp.CoverageInput) (string, error) {
	t.Helper()
	return call(t, mcp.RegisterCoverage, cli, "gavel_coverage", input)
}

func runTrends(t *testing.T, cli *executor.CLI, input mcp.TrendsInput) (string, error) {
	t.Helper()
	return call(t, mcp.RegisterTrends, cli, "gavel_trends", input)
}

func trendsOf(t *testing.T, data string, project string, branch string, allBranches bool) (string, error) {
	t.Helper()
	return runTrends(t, fakeCLI(t, data), mcp.TrendsInput{Project: project, Branch: branch, AllBranches: allBranches})
}

func readArchitecture(t *testing.T, cli *executor.CLI) (*sdk.ReadResourceResult, error) {
	t.Helper()
	server := sdk.NewServer(&sdk.Implementation{Name: "gavel", Version: "test"}, nil)
	mcp.RegisterArchitecture(server, cli)
	serverSide, clientSide := sdk.NewInMemoryTransports()
	ctx := context.Background()
	connected, err := server.Connect(ctx, serverSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, connected.Close()) })
	session, err := sdk.NewClient(&sdk.Implementation{Name: "client", Version: "test"}, nil).Connect(ctx, clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })
	result, err := session.ReadResource(ctx, &sdk.ReadResourceParams{URI: "gavel://architecture"})
	if err != nil {
		return nil, fmt.Errorf("read the architecture resource: %w", err)
	}
	return result, nil
}

func formatJudgeOutput(t *testing.T, outcome executor.Outcome) (string, error) {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-gavel")
	content := "#!/bin/sh\ncat <<'ENDOUT'\n" + outcome.Stdout + "\nENDOUT\ncat >&2 <<'ENDERR'\n" + outcome.Stderr + "ENDERR\nexit " + strconv.Itoa(outcome.ExitCode) + "\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return runJudge(t, executor.NewWithBinary(script, dir), mcp.JudgeInput{})
}

func judgeArgs(t *testing.T, input mcp.JudgeInput) []string {
	t.Helper()
	cli, args := fakeCLICapturingArgs(t, `{"projects":[{"name":"core","verdict":"pass","rulings":[]}]}`)
	_, err := runJudge(t, cli, input)
	require.NoError(t, err)
	return strings.Fields(args())
}

type trendScope struct {
	Branch      string
	AllBranches bool
}

func formatTrendsOutput(t *testing.T, data []byte, project string, scope trendScope) (string, error) {
	t.Helper()
	return trendsOf(t, string(data), project, scope.Branch, scope.AllBranches)
}

func trendTimeAgo(t *testing.T, iso string) string {
	t.Helper()
	document := `{"runs":[{"commit_sha":"abc","branch":"main","total_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"` + iso + `"}]}`
	result, err := trendsOf(t, document, "core", "", false)
	require.NoError(t, err)
	for _, line := range strings.Split(result, "\n") {
		if strings.HasPrefix(line, "abc ") {
			return line[strings.LastIndex(line, " | ")+len(" | "):]
		}
	}
	require.Fail(t, "no row for the run", result)
	return ""
}

func compressRanges(t *testing.T, lines []int) string {
	t.Helper()
	encoded, err := json.Marshal(lines)
	require.NoError(t, err)
	document := `{"projects":[{"name":"core","verdict":"pass","coverage_percent":50.0,"coverage_by_file":[{"file_path":"a.go","covered_lines":1,"total_lines":2,"percent":50.0,"covered":[],"uncovered":` + string(encoded) + `}]}]}`
	result, err := runCoverage(t, fakeCLI(t, document), mcp.CoverageInput{Files: []string{"a.go"}})
	require.NoError(t, err)
	_, ranges, found := strings.Cut(result, "uncovered: ")
	if !found {
		return ""
	}
	line, _, _ := strings.Cut(ranges, "\n")
	return line
}
