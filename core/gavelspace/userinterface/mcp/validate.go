package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type ValidateInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
}

func RegisterValidate(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Name:        "gavel_validate",
		Description: "Check that the workspace can be run: reads gavel.yaml as a run does, checks the Bazel files gavel installs and .gavel/architecture.yml. Returns the report of gavel validate, with what to do for each problem found.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input ValidateInput) (*mcp.CallToolResult, any, error) {
		result, err := runValidate(ctx, cli, input)
		if err != nil {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: result}}}, nil, nil
	})
}

func runValidate(ctx context.Context, cli *executor.CLI, input ValidateInput) (string, error) {
	output, _, err := cli.RunIn(ctx, input.Gavelspace, "validate")
	if err != nil {
		return "", fmt.Errorf("execute gavel validate: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}
