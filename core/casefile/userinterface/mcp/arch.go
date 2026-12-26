package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type ArchInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	Project    string `json:"project,omitempty"    jsonschema:"Analyze only this project (omit for all projects)"`
}

func RegisterArch(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Name:        "gavel_arch",
		Description: "Check architecture layer violations (DDD layer rules). Returns per-project violations with rule, source and target packages. Runs gavel lint, so it does not run the tests.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input ArchInput) (*mcp.CallToolResult, any, error) {
		result, err := runArch(ctx, cli, input)
		if err != nil {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: result}}}, nil, nil
	})
}

func runArch(ctx context.Context, cli *executor.CLI, input ArchInput) (string, error) {
	args := []string{"lint", "--no-baseline-update"}
	if input.Project != "" {
		args = append(args, "--project", input.Project)
	}

	output, _, err := cli.RunInJSON(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel lint: %w", err)
	}

	return formatArchOutput(output)
}

const archSubtype = "architecture"

func architectureNotEvaluated(proj judgeProject) (string, bool) {
	for _, ruling := range proj.Rulings {
		if ruling.Subtype != archSubtype {
			continue
		}
		switch {
		case ruling.notEvaluated():
			return "the run did not collect architecture evidence", true
		case !ruling.Passed && proj.ViolationsCount == 0:
			return ruling.Detail, true
		}
		return "", false
	}
	if proj.ViolationsCount > 0 {
		return "", false
	}
	return "its gate has no architecture rule", true
}

func formatArchOutput(output []byte) (string, error) {
	var resp judgeResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", fmt.Errorf("parse lint output: %w", err)
	}

	totalViolations := 0
	var skipped strings.Builder
	var evaluated []string
	for _, proj := range resp.Projects {
		totalViolations += proj.ViolationsCount
		if reason, notEvaluated := architectureNotEvaluated(proj); notEvaluated {
			fmt.Fprintf(&skipped, "## %s — architecture was not evaluated: %s\n", proj.Name, reason)
			continue
		}
		evaluated = append(evaluated, proj.Name)
	}
	if skipped.Len() > 0 {
		skipped.WriteString("\n")
	}

	notice := incompleteAnalysisNotice(judgeToolFailures(resp)) + skipped.String()
	if totalViolations == 0 {
		switch {
		case skipped.Len() == 0 && notice != "":
			return notice + "No architecture violation was reported by the part of the analysis that ran.\n", nil
		case skipped.Len() == 0:
			return "No architecture violations found.", nil
		case len(evaluated) == 0:
			return notice, nil
		}
		return notice + "No architecture violation was reported by " + strings.Join(evaluated, ", ") + ".\n", nil
	}

	var builder strings.Builder
	builder.WriteString(notice)
	for _, proj := range resp.Projects {
		if proj.ViolationsCount == 0 {
			continue
		}
		fmt.Fprintf(&builder, "## %s — %d violations\n\n", proj.Name, proj.ViolationsCount)
		for _, violation := range proj.Violations {
			marker := ""
			if violation.Status == statusNew {
				marker = "  " + statusNewLabel
			}
			fmt.Fprintf(&builder, "  %s: %s → %s%s\n", violation.Rule, violation.SourcePkg, violation.TargetPkg, marker)
			if violation.Message != "" {
				fmt.Fprintf(&builder, "    %s\n", violation.Message)
			}
		}
		builder.WriteString("\n")
	}

	return builder.String(), nil
}
