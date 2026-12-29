package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func TestRunInit_Success(t *testing.T) {
	cli := fakeCLI(t, "Gavel initialized successfully.")

	result, err := runInit(context.Background(), cli, InitInput{From: "gavel.yaml"})

	require.NoError(t, err)
	assert.Contains(t, result, "initialized")
}

func TestRunInit_Failure(t *testing.T) {
	cli := fakeCLIWithExitCode(t, "missing gavel.yaml", 1)

	_, err := runInit(context.Background(), cli, InitInput{From: "missing.yaml"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavel init failed")
	assert.Contains(t, err.Error(), "missing gavel.yaml")
}

func TestInit_TheReasonOfTheCLIReachesTheToolAsAnError(t *testing.T) {
	result := executor.Answer(runInit(context.Background(), failingCLI(t), InitInput{From: "x.yaml"}))

	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].(*mcp.TextContent).Text, "command failed")
}

func TestRunValidate_Valid(t *testing.T) {
	cli := fakeCLI(t, "VALID  Gavel structure is valid")

	result, err := runValidate(context.Background(), cli, ValidateInput{})

	require.NoError(t, err)
	assert.Equal(t, "VALID  Gavel structure is valid", result)
}

func TestRunValidate_Invalid(t *testing.T) {
	cli := fakeCLIWithExitCode(t, "INVALID  Gavel structure has issues\n  · missing .bazelrc include\n\nCorrect it by hand: gavel init does not rewrite it.", 1)

	result, err := runValidate(context.Background(), cli, ValidateInput{})

	require.NoError(t, err)
	assert.Equal(t, "INVALID  Gavel structure has issues\n  · missing .bazelrc include\n\nCorrect it by hand: gavel init does not rewrite it.", result)
	assert.NotContains(t, result, "Run `gavel init` to fix")
}

func TestRunInit_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runInit(context.Background(), cli, InitInput{From: "gavel.yaml"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavel init failed")
	assert.Contains(t, err.Error(), "command failed")
}

func TestRunInit_WithGavelspace(t *testing.T) {
	cli := fakeCLI(t, "Initialized.")
	result, err := runInit(context.Background(), cli, InitInput{From: "gavel.yaml", Gavelspace: t.TempDir()})
	require.NoError(t, err)
	assert.Contains(t, result, "Initialized")
}

func TestRunValidate_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runValidate(context.Background(), cli, ValidateInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavel validate failed")
	assert.Contains(t, err.Error(), "command failed")
}

func TestRunValidate_WithGavelspace(t *testing.T) {
	cli := fakeCLI(t, "all checks passed")
	result, err := runValidate(context.Background(), cli, ValidateInput{Gavelspace: t.TempDir()})
	require.NoError(t, err)
	assert.Equal(t, "all checks passed", result)
}

func echoingCLI(t *testing.T) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "echo-gavel")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\"\n"), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}

func TestRunInit_ReappliesTheFileAskedForInPlaceWhenItIsNotTheDefaultOne(t *testing.T) {
	given := "gavel.yaml"
	result, err := runInit(context.Background(), echoingCLI(t), InitInput{From: "gavel.yaml", Config: &given})

	require.NoError(t, err)
	assert.Equal(t, "init --from gavel.yaml --force --config gavel.yaml", result)
}

func TestRunInit_WithoutAConfigWritesTheDefaultFile(t *testing.T) {
	result, err := runInit(context.Background(), echoingCLI(t), InitInput{From: "ci/gavel.yaml"})

	require.NoError(t, err)
	assert.Equal(t, "init --from ci/gavel.yaml --force", result)
}

func TestInitDescription_SaysWhichFileItReplacesAndWhatElseItMayCreate(t *testing.T) {
	assert.Contains(t, initDescription, "replaces .gavel/gavel.yaml")
	assert.Contains(t, initDescription, "config")
	assert.Contains(t, initDescription, ".gavel/architecture.yml")
}

func argumentsOf(t *testing.T, input InitInput) []string {
	t.Helper()
	dir := t.TempDir()
	record := filepath.Join(dir, "arguments")
	script := filepath.Join(dir, "fake-gavel")
	body := "#!/bin/sh\nfor argument in \"$@\"; do printf '[%s]\\n' \"$argument\" >> " + record + "; done\n"
	require.NoError(t, os.WriteFile(script, []byte(body), 0o755))

	_, err := runInit(context.Background(), executor.NewWithBinary(script, dir), input)

	require.NoError(t, err)
	data, err := os.ReadFile(record)
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestRunInit_AConfigGivenEmptyReachesTheCLIAsGivenSoItIsRefused(t *testing.T) {
	empty := ""

	assert.Equal(t, []string{"[init]", "[--from]", "[gavel.yaml]", "[--force]", "[--config]", "[]"}, argumentsOf(t, InitInput{From: "gavel.yaml", Config: &empty}))
}

func TestRunInit_WithoutConfigNoConfigFlagIsPassed(t *testing.T) {
	assert.Equal(t, []string{"[init]", "[--from]", "[gavel.yaml]", "[--force]"}, argumentsOf(t, InitInput{From: "gavel.yaml"}))
}

func TestInitTool_AConfigGivenEmptyInTheCallIsKeptAndPassedToTheCLI(t *testing.T) {
	dir := t.TempDir()
	record := filepath.Join(dir, "arguments")
	script := filepath.Join(dir, "fake-gavel")
	body := "#!/bin/sh\nfor argument in \"$@\"; do printf '[%s]\\n' \"$argument\" >> " + record + "; done\n"
	require.NoError(t, os.WriteFile(script, []byte(body), 0o755))
	server := mcp.NewServer(&mcp.Implementation{Name: "gavel", Version: "test"}, nil)
	RegisterInit(server, executor.NewWithBinary(script, dir))
	serverSide, clientSide := mcp.NewInMemoryTransports()
	ctx := context.Background()
	connected, err := server.Connect(ctx, serverSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, connected.Close()) })
	session, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "test"}, nil).Connect(ctx, clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })

	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "gavel_init", Arguments: map[string]any{"from": "x.yaml", "config": ""}})

	require.NoError(t, err)
	require.False(t, result.IsError)
	data, err := os.ReadFile(record)
	require.NoError(t, err)
	assert.Equal(t, "[init]\n[--from]\n[x.yaml]\n[--force]\n[--config]\n[]\n", string(data))
}

func TestRunInit_ARelativeFromIsReadInTheWorkspaceBazelRunWasStartedFrom(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "gavel.yaml"), []byte("name: here"), 0o644))
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", workspace)
	t.Chdir(t.TempDir())
	scriptDir := t.TempDir()
	script := filepath.Join(scriptDir, "reading-gavel")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ncat \"$3\"\n"), 0o755))

	result, err := runInit(context.Background(), executor.NewWithBinary(script, ""), InitInput{From: ".gavel/gavel.yaml"})

	require.NoError(t, err)
	assert.Equal(t, "name: here", result)
}

func TestDescribeRule_SaysTheThresholdsUnderTheNamesTheCLIPublishes(t *testing.T) {
	rule := gateRule{Subtype: "code_quality", Thresholds: map[string]float64{"max_warning": 10, "max_error": 0}}

	assert.Equal(t, "code_quality: max_error 0, max_warning 10", describeRule(rule))
}
