package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type ValidateInput struct {
	given      executor.Given
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
}

func RegisterValidate(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Name:        "gavel_validate",
		Description: "Check that the workspace can be run: reads gavel.yaml as a run does, checks the Bazel files gavel installs and .gavel/architecture.yml, and asks Bazel whether it accepts the workspace (analysis only, nothing is built; Bazel runs code of the workspace to answer, as in gavel_judge; it can take a while with a cold cache). Returns the report of gavel validate, with what to do for each problem found.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input ValidateInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runValidate(ctx, cli, input)), nil, nil
	})
}

func (input *ValidateInput) UnmarshalJSON(data []byte) error {
	type plain ValidateInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_validate: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_validate: %w", err)
	}
	return nil
}

func runValidate(ctx context.Context, cli *executor.CLI, input ValidateInput) (string, error) {
	if refusal := input.given.RefusalOf("gavelspace"); refusal != "" {
		return "", errors.New(refusal)
	}
	outcome, err := cli.RunIn(ctx, input.Gavelspace, "validate")
	if err != nil {
		return "", fmt.Errorf("execute gavel validate: %w", err)
	}
	report := strings.TrimSpace(outcome.Stdout)
	if report == "" && outcome.ExitCode != 0 {
		return "", fmt.Errorf("gavel validate failed: %s", outcome.Said())
	}
	return report, nil
}
