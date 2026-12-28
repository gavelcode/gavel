package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

const defaultFindingsLimit = 100

type FindingsInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	Project    string `json:"project,omitempty"    jsonschema:"Analyze only this project (omit for all projects)"`
	Rule       string `json:"rule,omitempty"       jsonschema:"Keep only findings whose rule id matches (omit for all rules)"`
	Severity   string `json:"severity,omitempty"   jsonschema:"Keep only findings of this severity: error, warning, note (omit for all)"`
	Limit      int    `json:"limit,omitempty"      jsonschema:"Maximum findings to list in detail; the by-rule summary always counts all matches (default 100)"`

	IncludeAccepted bool `json:"include_accepted,omitempty" jsonschema:"Also list the findings that are already accepted by the baseline (default: only what is new, plus how many are accepted)"`
}

func RegisterFindings(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Name:        "gavel_findings",
		Description: "List the findings that are new for the quality gate that CI uses, across a project, in one call: a by-rule summary plus a flat file:line list, and how many findings are already accepted by the baseline (include_accepted: true lists those too). Without a baseline to compare with, everything counts as new and the answer says so. Runs gavel lint (findings only, no coverage). Filter by project, rule, or severity. Use it for what gavel_judge cuts off after 50.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input FindingsInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runFindings(ctx, cli, input)), nil, nil
	})
}

func runFindings(ctx context.Context, cli *executor.CLI, input FindingsInput) (string, error) {
	input.Severity = strings.TrimSpace(input.Severity)
	if input.Severity != "" {
		if err := evidencedto.CheckSeverity(input.Severity); err != nil {
			return "", fmt.Errorf("check the filters: %w", err)
		}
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

	var resp lintResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", fmt.Errorf("parse lint output: %w", err)
	}

	notice := incompleteAnalysisNotice(lintToolFailures(resp))
	unlooked := projectsNobodyLooked(resp)
	found := filterFindings(resp, input.Rule, input.Severity)
	if len(found.all()) == 0 {
		if reported := countFindings(resp); reported > 0 && (input.Rule != "" || input.Severity != "") {
			return notice + noMatchAnswer(input, reported) + "\n", nil
		}
		if notice != "" {
			return notice + "No finding was reported by the part of the analysis that ran.\n", nil
		}
		if len(unlooked) == len(resp.Projects) {
			return notice + noAnalyzerReported(unlooked), nil
		}
		return notice + noAnalyzerReported(unlooked) + "No findings.", nil
	}
	if len(found.fresh) == 0 && !input.IncludeAccepted {
		return notice + fmt.Sprintf("No new findings (%d already accepted).\n", len(found.accepted)), nil
	}

	sortFindingsByPlace(found.fresh)
	sortFindingsByPlace(found.accepted)

	limit := input.Limit
	if limit <= 0 {
		limit = defaultFindingsLimit
	}
	return notice + renderFindings(found, input.IncludeAccepted, limit), nil
}

func projectsNobodyLooked(resp lintResponse) []string {
	var names []string
	for _, project := range resp.Projects {
		if project.nobodyLooked() {
			names = append(names, project.Name)
		}
	}
	return names
}

func noAnalyzerReported(projects []string) string {
	if len(projects) == 0 {
		return ""
	}
	return fmt.Sprintf("No analyzer looked for findings in %s: 0 findings does not mean that the code is clean.\n\n", strings.Join(projects, ", "))
}

func countFindings(resp lintResponse) int {
	total := 0
	for _, project := range resp.Projects {
		total += len(project.Findings)
	}
	return total
}

func noMatchAnswer(input FindingsInput, reported int) string {
	var filters []string
	if input.Rule != "" {
		filters = append(filters, fmt.Sprintf("rule %q", input.Rule))
	}
	if input.Severity != "" {
		filters = append(filters, fmt.Sprintf("severity %q", input.Severity))
	}
	noun, filter := "findings", "filters"
	if reported == 1 {
		noun = "finding"
	}
	if len(filters) == 1 {
		filter = "filter"
	}
	return fmt.Sprintf("No finding matches %s (%d %s without the %s).", strings.Join(filters, " and "), reported, noun, filter)
}

type sortedFindings struct {
	fresh      []lintFinding
	accepted   []lintFinding
	uncompared []string
}

func (found sortedFindings) all() []lintFinding {
	return append(append([]lintFinding(nil), found.fresh...), found.accepted...)
}

func filterFindings(resp lintResponse, rule, severity string) sortedFindings {
	var found sortedFindings
	for _, project := range resp.Projects {
		uncompared := !project.compared()
		for _, finding := range project.Findings {
			if rule != "" && finding.RuleID != rule {
				continue
			}
			if severity != "" && finding.Severity != severity {
				continue
			}
			if uncompared && !slices.Contains(found.uncompared, project.Name) {
				found.uncompared = append(found.uncompared, project.Name)
			}
			if finding.accepted() {
				found.accepted = append(found.accepted, finding)
				continue
			}
			found.fresh = append(found.fresh, finding)
		}
	}
	return found
}

func noBaselineNote(projects []string) string {
	return fmt.Sprintf("No baseline to compare with for %s: every finding there counts as new.\n", strings.Join(projects, ", "))
}

func noArchitectureBaselineNote(projects []string) string {
	return fmt.Sprintf("No baseline of the architecture to compare with for %s: every violation there counts as new.\n", strings.Join(projects, ", "))
}

func renderFindings(found sortedFindings, includeAccepted bool, limit int) string {
	var builder strings.Builder
	if len(found.uncompared) > 0 {
		builder.WriteString(noBaselineNote(found.uncompared) + "\n")
	}
	title := "New findings"
	if len(found.uncompared) > 0 && len(found.accepted) == 0 {
		title = "Findings"
	}
	fmt.Fprintf(&builder, "# %s (%d)\n\n", title, len(found.fresh))
	if len(found.fresh) > 0 {
		fmt.Fprintf(&builder, "By rule: %s\n\n", summarizeByRule(found.fresh))
	}
	shown := found.fresh
	if len(shown) > limit {
		shown = shown[:limit]
	}
	for _, finding := range shown {
		writeFindingLine(&builder, finding)
	}
	if len(found.fresh) > limit {
		fmt.Fprintf(&builder, "\nShowing %d of %d — the counts above are complete; the list is a sample. Filter with rule=/severity=, raise limit=, or use gavel_judge for the verdict.\n", limit, len(found.fresh))
	}
	switch {
	case len(found.accepted) > 0 && includeAccepted:
		fmt.Fprintf(&builder, "\nAlready accepted (%d):\n", len(found.accepted))
		shownAccepted := found.accepted
		if len(shownAccepted) > limit {
			shownAccepted = shownAccepted[:limit]
		}
		for _, finding := range shownAccepted {
			writeAcceptedLine(&builder, finding)
		}
		if len(found.accepted) > limit {
			fmt.Fprintf(&builder, "\nShowing %d of %d already accepted — raise limit= to list more.\n", limit, len(found.accepted))
		}
	case len(found.accepted) > 0:
		fmt.Fprintf(&builder, "\n%d already accepted; include_accepted: true lists them.\n", len(found.accepted))
	}
	return builder.String()
}

func writeAcceptedLine(builder *strings.Builder, found lintFinding) {
	fmt.Fprintf(builder, "  %s [%s] %s (%s:%s) [already accepted]\n", found.place(), found.Severity, found.Message, found.Tool, found.RuleID)
}

func summarizeByRule(findings []lintFinding) string {
	counts := map[string]int{}
	var order []string
	for _, f := range findings {
		if counts[f.RuleID] == 0 {
			order = append(order, f.RuleID)
		}
		counts[f.RuleID]++
	}
	sort.SliceStable(order, func(i, j int) bool {
		if counts[order[i]] != counts[order[j]] {
			return counts[order[i]] > counts[order[j]]
		}
		return order[i] < order[j]
	})

	parts := make([]string, len(order))
	for i, rule := range order {
		parts[i] = fmt.Sprintf("%d %s", counts[rule], rule)
	}
	return strings.Join(parts, ", ")
}
