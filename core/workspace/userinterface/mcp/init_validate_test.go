package mcp_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func TestInit_Success(t *testing.T) {
	cli := fakeCLI(t, "Gavel initialized successfully.")

	text, isError := call(t, cli, "gavel_init", map[string]any{"from": "gavel.yaml"})

	require.False(t, isError, text)
	assert.Contains(t, text, "initialized")
}

func TestInit_Failure(t *testing.T) {
	cli := fakeCLIWithExitCode(t, "missing gavel.yaml", 1)

	text, isError := call(t, cli, "gavel_init", map[string]any{"from": "missing.yaml"})

	require.True(t, isError)
	assert.Contains(t, text, "gavel init failed")
	assert.Contains(t, text, "missing gavel.yaml")
}

func TestInit_TheReasonOfTheCLIReachesTheToolAsAnError(t *testing.T) {
	text, isError := call(t, failingCLI(t), "gavel_init", map[string]any{"from": "x.yaml"})

	require.True(t, isError)
	assert.Contains(t, text, "gavel init failed")
	assert.Contains(t, text, "command failed")
}

func TestValidate_Valid(t *testing.T) {
	cli := fakeCLI(t, "VALID  Gavel structure is valid")

	text, isError := call(t, cli, "gavel_validate", nil)

	require.False(t, isError, text)
	assert.Equal(t, "VALID  Gavel structure is valid", text)
}

func TestValidate_Invalid(t *testing.T) {
	cli := fakeCLIWithExitCode(t, "INVALID  Gavel structure has issues\n  · missing .bazelrc include\n\nCorrect it by hand: gavel init does not rewrite it.", 1)

	text, isError := call(t, cli, "gavel_validate", nil)

	require.False(t, isError, text)
	assert.Equal(t, "INVALID  Gavel structure has issues\n  · missing .bazelrc include\n\nCorrect it by hand: gavel init does not rewrite it.", text)
	assert.NotContains(t, text, "Run `gavel init` to fix")
}

func TestValidate_CLIError(t *testing.T) {
	text, isError := call(t, failingCLI(t), "gavel_validate", nil)

	require.True(t, isError)
	assert.Contains(t, text, "gavel validate failed")
	assert.Contains(t, text, "command failed")
}

func TestInit_WithGavelspace(t *testing.T) {
	cli := fakeCLI(t, "Initialized.")

	text, isError := call(t, cli, "gavel_init", map[string]any{"from": "gavel.yaml", "gavelspace": t.TempDir()})

	require.False(t, isError, text)
	assert.Contains(t, text, "Initialized")
}

func TestValidate_WithGavelspace(t *testing.T) {
	cli := fakeCLI(t, "all checks passed")

	text, isError := call(t, cli, "gavel_validate", map[string]any{"gavelspace": t.TempDir()})

	require.False(t, isError, text)
	assert.Equal(t, "all checks passed", text)
}

func TestInit_ReappliesTheFileAskedForInPlaceWhenItIsNotTheDefaultOne(t *testing.T) {
	text, isError := call(t, echoingCLI(t), "gavel_init", map[string]any{"from": "gavel.yaml", "config": "gavel.yaml"})

	require.False(t, isError, text)
	assert.Equal(t, "init --from gavel.yaml --force --config gavel.yaml --keep-declaration", text)
}

func TestInit_WithoutAConfigWritesTheDefaultFile(t *testing.T) {
	text, isError := call(t, echoingCLI(t), "gavel_init", map[string]any{"from": "ci/gavel.yaml"})

	require.False(t, isError, text)
	assert.Equal(t, "init --from ci/gavel.yaml --force --keep-declaration", text)
}

func TestInitDescription_SaysWhichFileItReplacesAndWhatElseItMayCreate(t *testing.T) {
	tools, err := sessionOver(t, fakeCLI(t, "")).ListTools(context.Background(), nil)
	require.NoError(t, err)

	var description string
	for _, tool := range tools.Tools {
		if tool.Name == "gavel_init" {
			description = tool.Description
		}
	}

	assert.Contains(t, description, "written to .gavel/gavel.yaml")
	assert.Contains(t, description, "config")
	assert.Contains(t, description, ".gavel/architecture.yml")
}

func argumentsGiven(t *testing.T, arguments map[string]any) []string {
	t.Helper()
	dir := t.TempDir()
	record := filepath.Join(dir, "arguments")
	script := filepath.Join(dir, "fake-gavel")
	body := "#!/bin/sh\nfor argument in \"$@\"; do printf '[%s]\\n' \"$argument\" >> " + record + "; done\n"
	require.NoError(t, os.WriteFile(script, []byte(body), 0o755))

	text, isError := call(t, executor.NewWithBinary(script, dir), "gavel_init", arguments)

	require.False(t, isError, text)
	data, err := os.ReadFile(record)
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestInit_AConfigGivenEmptyReachesTheCLIAsGivenSoItIsRefused(t *testing.T) {
	given := argumentsGiven(t, map[string]any{"from": "gavel.yaml", "config": ""})

	assert.Equal(t, []string{"[init]", "[--from]", "[gavel.yaml]", "[--force]", "[--config]", "[]", "[--keep-declaration]"}, given)
}

func TestInit_WithoutConfigNoConfigFlagIsPassed(t *testing.T) {
	given := argumentsGiven(t, map[string]any{"from": "gavel.yaml"})

	assert.Equal(t, []string{"[init]", "[--from]", "[gavel.yaml]", "[--force]", "[--keep-declaration]"}, given)
}

func TestInit_ARelativeFromIsReadInTheWorkspaceBazelRunWasStartedFrom(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "gavel.yaml"), []byte("name: here"), 0o644))
	t.Setenv("BUILD_WORKSPACE_DIRECTORY", workspace)
	t.Chdir(t.TempDir())
	scriptDir := t.TempDir()
	script := filepath.Join(scriptDir, "reading-gavel")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ncat \"$3\"\n"), 0o755))

	text, isError := call(t, executor.NewWithBinary(script, ""), "gavel_init", map[string]any{"from": ".gavel/gavel.yaml"})

	require.False(t, isError, text)
	assert.Equal(t, "name: here", text)
}

func TestInit_AlwaysKeepsTheDeclarationWhateverTheInputs(t *testing.T) {
	for name, arguments := range map[string]map[string]any{
		"only from":         {"from": "gavel.yaml"},
		"a config":          {"from": "gavel.yaml", "config": "ci/gavel.yaml"},
		"a gavelspace":      {"from": "gavel.yaml", "gavelspace": t.TempDir()},
		"a config outside":  {"from": "gavel.yaml", "config": "../outside.yaml"},
		"an empty config":   {"from": "gavel.yaml", "config": ""},
		"a root config too": {"from": "gavel.yaml", "config": "gavel.yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Contains(t, argumentsGiven(t, arguments), "[--keep-declaration]")
		})
	}
}

func TestInitDescription_SaysThatADeclarationThatExistsIsNeverChanged(t *testing.T) {
	tools, err := sessionOver(t, fakeCLI(t, "")).ListTools(context.Background(), nil)
	require.NoError(t, err)

	for _, tool := range tools.Tools {
		if tool.Name != "gavel_init" {
			continue
		}
		assert.Contains(t, tool.Description, "never changes a declaration that the workspace already has")
		assert.Contains(t, tool.Description, "exactly the same content")
		assert.Contains(t, tool.Description, "a person changes it")
		assert.Contains(t, tool.Description, "inside the workspace")
		assert.NotContains(t, tool.Description, "It replaces .gavel/gavel.yaml, or the file named by config, with the one given in from")
		encoded, marshalErr := json.Marshal(tool.InputSchema)
		require.NoError(t, marshalErr)
		assert.Contains(t, string(encoded), "must be the same file as the declaration")
		assert.Contains(t, string(encoded), "no other place")
		return
	}
	t.Fatal("gavel_init is not registered")
}
