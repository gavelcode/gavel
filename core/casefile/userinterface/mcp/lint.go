package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type LintFileInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	File       string `json:"file"                 jsonschema:"Path of the file, relative to the workspace root or absolute; it must exist inside the workspace"`
	Project    string `json:"project,omitempty"     jsonschema:"Project name (analyzes all projects if omitted)"`

	IncludeAccepted bool `json:"include_accepted,omitempty" jsonschema:"Also list the findings of the file that are already accepted by the baseline (default: only what is new, plus how many are accepted)"`
}

func RegisterLintFile(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Name:        "gavel_lint_file",
		Description: "Call it after changing a file. Returns the findings of that file that are new for the quality gate that CI uses, plus how many are already accepted by the baseline (include_accepted: true lists those too); fix what is new. Without a baseline to compare with, everything counts as new and the answer says so. Runs gavel lint on the target that owns the file (findings only, no coverage). A path outside the workspace, or of a file that does not exist, is an error. gavel_judge is the verdict for the whole project.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input LintFileInput) (*mcp.CallToolResult, any, error) {
		result, err := runLintFile(ctx, cli, input)
		if err != nil {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: result}}}, nil, nil
	})
}

type lintFinding struct {
	Tool        string `json:"tool"`
	RuleID      string `json:"rule_id"`
	Severity    string `json:"severity"`
	FilePath    string `json:"file_path"`
	Line        int    `json:"line"`
	Message     string `json:"message"`
	Fingerprint string `json:"fingerprint"`
	Status      string `json:"status,omitempty"`
	Provenance  string `json:"provenance,omitempty"`
}

const bridgeLabel = "[bridge — not guaranteed by gavel]"

const provenanceBridge = "bridge"

func isBridge(provenance string) bool { return provenance == provenanceBridge }

type lintResponse struct {
	Projects []lintProject `json:"projects"`
}

type lintProject struct {
	Name         string             `json:"name"`
	TargetFile   string             `json:"target_file,omitempty"`
	Delta        *judgeDelta        `json:"delta,omitempty"`
	Findings     []lintFinding      `json:"findings"`
	ToolFailures []judgeToolFailure `json:"tool_failures,omitempty"`
}

func (project lintProject) compared() bool { return project.Delta != nil && project.Delta.HasPrevious }

const noTargetBuildsFile = "no Bazel target builds "

func lintFileArgs(input LintFileInput) []string {
	args := []string{"lint", "--no-baseline-update", "--target-file", input.File}
	if input.Project != "" {
		args = append(args, "--project", input.Project)
	}
	return args
}

func runLintFile(ctx context.Context, cli *executor.CLI, input LintFileInput) (string, error) {
	output, _, err := cli.RunInJSON(ctx, input.Gavelspace, lintFileArgs(input)...)
	if err != nil {
		if _, answer, found := strings.Cut(err.Error(), noTargetBuildsFile); found {
			return strings.TrimSpace(noTargetBuildsFile + answer), nil
		}
		return "", fmt.Errorf("execute gavel lint: %w", err)
	}

	var resp lintResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", fmt.Errorf("parse lint output: %w", err)
	}

	file := input.File
	var found sortedFindings
	for _, project := range resp.Projects {
		target := project.TargetFile
		if target == "" {
			target = path.Clean(filepath.ToSlash(input.File))
		}
		file = target
		for _, finding := range project.Findings {
			if finding.FilePath != target {
				continue
			}
			if !project.compared() && !slices.Contains(found.uncompared, project.Name) {
				found.uncompared = append(found.uncompared, project.Name)
			}
			if finding.accepted() {
				found.accepted = append(found.accepted, finding)
				continue
			}
			found.fresh = append(found.fresh, finding)
		}
	}
	return renderFileFindings(file, found, input.IncludeAccepted, incompleteAnalysisNotice(lintToolFailures(resp))), nil
}

func renderFileFindings(file string, found sortedFindings, includeAccepted bool, notice string) string {
	sortFindingsByPlace(found.fresh)
	sortFindingsByPlace(found.accepted)
	var builder strings.Builder
	builder.WriteString(notice)
	if len(found.uncompared) > 0 {
		builder.WriteString(noBaselineNote(found.uncompared))
	}
	switch {
	case len(found.fresh) == 0 && len(found.accepted) == 0 && notice != "":
		fmt.Fprintf(&builder, "Nothing was reported for %s by the part of the analysis that ran.\n", file)
		return builder.String()
	case len(found.fresh) == 0 && len(found.accepted) == 0:
		return fmt.Sprintf("No findings in %s", file)
	case len(found.fresh) == 0:
		fmt.Fprintf(&builder, "No new findings in %s (%d already accepted)", file, len(found.accepted))
		if !includeAccepted {
			return builder.String()
		}
		builder.WriteString(":\n")
	default:
		title := "New findings in"
		if len(found.uncompared) > 0 && len(found.accepted) == 0 {
			title = "Findings in"
		}
		fmt.Fprintf(&builder, "# %s %s (%d)\n\n", title, file, len(found.fresh))
		for _, finding := range found.fresh {
			fmt.Fprintf(&builder, "Line %d: [%s] %s (%s:%s)", finding.Line, finding.Severity, finding.Message, finding.Tool, finding.RuleID)
			if isBridge(finding.Provenance) {
				builder.WriteString(" " + bridgeLabel)
			}
			builder.WriteString("\n")
		}
	}
	switch {
	case len(found.accepted) > 0 && includeAccepted:
		if len(found.fresh) > 0 {
			fmt.Fprintf(&builder, "\nAlready accepted (%d):\n", len(found.accepted))
		}
		for _, finding := range found.accepted {
			fmt.Fprintf(&builder, "Line %d: [%s] %s (%s:%s) [already accepted]\n", finding.Line, finding.Severity, finding.Message, finding.Tool, finding.RuleID)
		}
	case len(found.accepted) > 0:
		fmt.Fprintf(&builder, "\n%d already accepted; include_accepted: true lists them.\n", len(found.accepted))
	}
	return builder.String()
}
