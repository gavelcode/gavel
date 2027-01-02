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

type ArchInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	Project    string `json:"project,omitempty"    jsonschema:"Analyze only this project (omit for all projects)"`

	IncludeAccepted bool `json:"include_accepted,omitempty" jsonschema:"Also list the violations already accepted by the baseline (default: only what is new, plus how many are accepted)"`
	given           executor.Given
}

func RegisterArch(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: executor.RunsProjectCode(),
		Name:        "gavel_arch",
		Description: "Check architecture layer violations (DDD layer rules). Returns the new violations per project, with rule, source and target packages, and how many are already accepted by the baseline (include_accepted: true lists those too). Runs gavel lint, so it does not run the tests. Bazel runs code of the workspace to answer.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input ArchInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runArch(ctx, cli, input)), nil, nil
	})
}

func runArch(ctx context.Context, cli *executor.CLI, input ArchInput) (string, error) {
	if refusal := input.given.Refusal(); refusal != "" {
		return "", errors.New(refusal)
	}
	args := []string{"lint", "--no-baseline-update"}
	if input.Project != "" {
		args = append(args, "--project", input.Project)
	}

	outcome, err := cli.RunInJSON(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel lint: %w", err)
	}

	output := []byte(outcome.Stdout)

	return formatArchOutput(output, input.IncludeAccepted)
}

const archSubtype = "architecture"

func architectureUnanswered(proj judgeProject) (string, bool) {
	for _, ruling := range proj.Rulings {
		if ruling.Subtype != archSubtype {
			continue
		}
		switch {
		case ruling.notEvaluated():
			return "architecture was not evaluated: the run did not collect architecture evidence", true
		case !ruling.Passed && proj.Newness.violations() == 0:
			return "architecture rule failed: " + ruling.Detail, true
		}
		return "", false
	}
	if proj.Newness.violations() > 0 {
		return "", false
	}
	return "architecture was not evaluated: its gate has no architecture rule", true
}

func formatArchOutput(output []byte, includeAccepted bool) (string, error) {
	var resp judgeResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", fmt.Errorf("parse lint output: %w", err)
	}
	return saySkipped(resp.Skipped, len(resp.Projects) > 0, archAnswer(resp, includeAccepted)), nil
}

func archAnswer(resp judgeResponse, includeAccepted bool) string {
	totalNew, totalAccepted := 0, 0
	var skipped strings.Builder
	var evaluated []string
	notJudged := false
	for _, proj := range resp.Projects {
		if !proj.judged() {
			notJudged = true
			continue
		}
		totalNew += proj.Newness.NewViolations
		totalAccepted += proj.Newness.AcceptedViolations
		if unanswered, skippedProject := architectureUnanswered(proj); skippedProject {
			fmt.Fprintf(&skipped, "## %s — %s\n", proj.Name, unanswered)
			continue
		}
		evaluated = append(evaluated, proj.Name)
	}
	if skipped.Len() > 0 {
		skipped.WriteString("\n")
	}

	notice := notesAndAgainst(notesOfJudge(resp)) + skipped.String()
	incomplete := incompleteIn(notesOfJudge(resp))
	if totalNew == 0 {
		clean := "No architecture violations found."
		reported := "No architecture violation was reported by "
		if totalAccepted > 0 {
			clean = fmt.Sprintf("No new architecture violations (%d already accepted).", totalAccepted)
			reported = "No new architecture violation was reported by "
		}
		left := skipped.Len() > 0 || notJudged
		switch {
		case left && len(evaluated) == 0:
			return notice
		case !left && incomplete:
			return notice + reported + "the part of the analysis that ran.\n"
		case !left && includeAccepted && totalAccepted > 0:
			return notice + strings.TrimSuffix(clean, ".") + ":\n\n" + acceptedViolationsBlock(resp)
		case !left:
			return notice + clean
		}
		return notice + reported + strings.Join(evaluated, ", ") + ".\n"
	}

	var builder strings.Builder
	builder.WriteString(notice)
	for _, proj := range resp.Projects {
		news := whatIsNew(proj)
		if news.counts.NewViolations == 0 {
			continue
		}
		if news.counts.ViolationsCompared {
			fmt.Fprintf(&builder, "## %s — %s (%d already accepted)\n\n", proj.Name, plural(news.counts.NewViolations, "new violation"), news.counts.AcceptedViolations)
		} else {
			fmt.Fprintf(&builder, "## %s — %s\n\n", proj.Name, plural(news.counts.NewViolations, "violation"))
		}
		for _, violation := range news.newViolations {
			writeViolation(&builder, violation)
		}
		builder.WriteString("\n")
	}
	switch {
	case includeAccepted:
		builder.WriteString(acceptedViolationsBlock(resp))
	case totalAccepted > 0:
		fmt.Fprintf(&builder, "%d already accepted; include_accepted: true lists them.\n", totalAccepted)
	}

	return builder.String()
}

func acceptedViolationsBlock(resp judgeResponse) string {
	var builder strings.Builder
	for _, proj := range resp.Projects {
		groups := groupAcceptedViolations(proj.Violations)
		if len(groups) == 0 {
			continue
		}
		fmt.Fprintf(&builder, "## %s — %s already accepted\n\n", proj.Name, plural(len(groups), "violation"))
		for _, group := range groups {
			writeViolation(&builder, group)
			builder.WriteString("    [already accepted]\n")
		}
		builder.WriteString("\n")
	}
	return builder.String()
}
