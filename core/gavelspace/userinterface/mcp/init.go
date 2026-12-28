package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type InitInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	From       string `json:"from"                 jsonschema:"Path to an existing gavel.yaml to use as input"`
}

func RegisterInit(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "gavel_init",
		Description: "Initialize Gavel in the workspace from an existing gavel.yaml. Installs Bazel aspects, registers tool dependencies in MODULE.bazel, sets up .bazelrc includes, and adds the gavel_lint_config filegroup to the root BUILD.bazel (or BUILD) file. A file that cannot be used, or that selects archtest or dddcheck with no architecture.yml to propose, changes nothing.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input InitInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runInit(ctx, cli, input)), nil, nil
	})
}

func runInit(ctx context.Context, cli *executor.CLI, input InitInput) (string, error) {
	args := []string{"init", "--from", input.From, "--force"}

	outcome, err := cli.RunIn(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel init: %w", err)
	}
	if outcome.ExitCode != 0 {
		return "", fmt.Errorf("gavel init failed: %s", outcome.Said())
	}
	return strings.TrimSpace(outcome.Stdout), nil
}
