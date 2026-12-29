package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type InitInput struct {
	Gavelspace string  `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	From       string  `json:"from"                 jsonschema:"Path to an existing gavel.yaml to use as input"`
	Config     *string `json:"config,omitempty"     jsonschema:"The declaration to write when it is not .gavel/gavel.yaml: give the same path as from to re-apply a declaration in place, for one at the root"`
}

const initDescription = "Initialize Gavel in the workspace from an existing gavel.yaml. It replaces .gavel/gavel.yaml, or the file named by config, with the one given in from; installs Bazel aspects, registers tool dependencies in .gavel/gavel.MODULE.bazel, sets up the .bazelrc and MODULE.bazel includes, and adds the gavel_lint_config filegroup to the root BUILD.bazel (or BUILD) file; and creates .gavel/architecture.yml, proposed from the folders of the repository, when the declaration selects archtest or dddcheck and there is none. A workspace declared by the root gavel.yaml is re-applied in place with from and config both set to that file. A file that cannot be used, or that selects archtest or dddcheck with no architecture.yml to propose, changes nothing."

func RegisterInit(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "gavel_init",
		Description: initDescription,
	}, func(ctx context.Context, req *mcp.CallToolRequest, input InitInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runInit(ctx, cli, input)), nil, nil
	})
}

func runInit(ctx context.Context, cli *executor.CLI, input InitInput) (string, error) {
	args := []string{"init", "--from", input.From, "--force"}
	if input.Config != nil {
		args = append(args, "--config", *input.Config)
	}

	outcome, err := cli.RunIn(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel init: %w", err)
	}
	if outcome.ExitCode != 0 {
		return "", fmt.Errorf("gavel init failed: %s", outcome.Said())
	}
	return strings.TrimSpace(outcome.Stdout), nil
}
