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

type InitInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	From       string `json:"from"                 jsonschema:"Path to the gavel.yaml to install. When the workspace already has a declaration, this must be the same file as the declaration (the same content, byte for byte): any difference is refused and nothing is changed"`
	given      executor.Given
	Config     *string `json:"config,omitempty"     jsonschema:"Where to write the first declaration: .gavel/gavel.yaml or gavel.yaml at the root of the workspace, no other place. When the workspace has a declaration it can only name that declaration, and nothing is written there. It is no way to change a declaration: that is refused too"`
}

const initDescription = "Install Gavel in the workspace for the gavel.yaml given in from. Gavel never changes a declaration that the workspace already has: when .gavel/gavel.yaml (or gavel.yaml at the root) exists, the file in from must have exactly the same content, and config can only name that declaration; any difference is refused and nothing is changed, because the declaration holds the quality gate that judges the work, the server that receives the token and what is analyzed: a person changes it, by editing the file or with the command gavel init --from. When it is the same, nothing is written to the declaration, and Gavel is installed for the declaration that is there. A workspace without a declaration gets the one in from, written to .gavel/gavel.yaml or gavel.yaml at the root, as read and validated once, and no other place. The call installs Bazel aspects, registers tool dependencies in .gavel/gavel.MODULE.bazel, sets up the .bazelrc and MODULE.bazel includes, and adds the gavel_lint_config filegroup to the root BUILD.bazel (or BUILD) file; and creates .gavel/architecture.yml, proposed from the folders of the repository, when the declaration selects archtest or dddcheck and there is none. Every file it writes must be inside the workspace once the links are followed, or the call changes nothing. A file that cannot be used, or that selects archtest or dddcheck with no architecture.yml to propose, changes nothing."

func RegisterInit(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "gavel_init",
		Description: initDescription,
	}, func(ctx context.Context, req *mcp.CallToolRequest, input InitInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runInit(ctx, cli, input)), nil, nil
	})
}

func (input *InitInput) UnmarshalJSON(data []byte) error {
	type plain InitInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_init: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_init: %w", err)
	}
	return nil
}

func runInit(ctx context.Context, cli *executor.CLI, input InitInput) (string, error) {
	if refusal := input.given.RefusalOf("gavelspace"); refusal != "" {
		return "", errors.New(refusal)
	}
	args := []string{"init", "--from", input.From, "--force"}
	if input.Config != nil {
		args = append(args, "--config", *input.Config)
	}
	args = append(args, "--keep-declaration")

	outcome, err := cli.RunIn(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel init: %w", err)
	}
	if outcome.ExitCode != 0 {
		return "", fmt.Errorf("gavel init failed: %s", outcome.Said())
	}
	return strings.TrimSpace(outcome.Stdout), nil
}
