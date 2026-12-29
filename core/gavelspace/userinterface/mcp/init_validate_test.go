package mcp

import (
	"context"
	"os"
	"path/filepath"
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
	result, err := runInit(context.Background(), echoingCLI(t), InitInput{From: "gavel.yaml", Config: "gavel.yaml"})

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
