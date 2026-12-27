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
		Description: "Check architecture layer violations (DDD layer rules). Returns the new violations per project, with rule, source and target packages, and how many are already accepted by the baseline. Runs gavel lint, so it does not run the tests.",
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
		case !ruling.Passed && proj.ViolationsCount == 0 && acceptedViolationsOf(proj) == 0:
			return ruling.Detail, true
		}
		return "", false
	}
	if proj.ViolationsCount > 0 || acceptedViolationsOf(proj) > 0 {
		return "", false
	}
	return "its gate has no architecture rule", true
}

func acceptedViolationsOf(proj judgeProject) int {
	return whatIsNew(proj).acceptedViolations
}

func formatArchOutput(output []byte) (string, error) {
	var resp judgeResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", fmt.Errorf("parse lint output: %w", err)
	}

	totalNew, totalAccepted := 0, 0
	var skipped strings.Builder
	var evaluated []string
	for _, proj := range resp.Projects {
		totalNew += len(whatIsNew(proj).newViolations)
		totalAccepted += acceptedViolationsOf(proj)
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
	if totalNew == 0 {
		clean := "No architecture violations found."
		reported := "No architecture violation was reported by "
		if totalAccepted > 0 {
			clean = fmt.Sprintf("No new architecture violations (%d already accepted).", totalAccepted)
			reported = "No new architecture violation was reported by "
		}
		switch {
		case skipped.Len() == 0 && notice != "":
			return notice + reported + "the part of the analysis that ran.\n", nil
		case skipped.Len() == 0:
			return clean, nil
		case len(evaluated) == 0:
			return notice, nil
		}
		return notice + reported + strings.Join(evaluated, ", ") + ".\n", nil
	}

	var builder strings.Builder
	builder.WriteString(notice)
	for _, proj := range resp.Projects {
		news := whatIsNew(proj)
		if len(news.newViolations) == 0 {
			continue
		}
		if news.compared {
			fmt.Fprintf(&builder, "## %s — %s (%d already accepted)\n\n", proj.Name, plural(len(news.newViolations), "new violation"), news.acceptedViolations)
		} else {
			fmt.Fprintf(&builder, "## %s — %s\n\nNo baseline to compare with: every violation counts as new.\n\n", proj.Name, plural(len(news.newViolations), "violation"))
		}
		for _, violation := range news.newViolations {
			fmt.Fprintf(&builder, "  %s: %s\n", violation.Rule, violationPlace(violation.SourcePkg, violation.TargetPkg))
			if violation.Message != "" {
				fmt.Fprintf(&builder, "    %s\n", violation.Message)
			}
		}
		builder.WriteString("\n")
	}

	return builder.String(), nil
}
