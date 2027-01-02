package mcp

import (
	"context"
	"encoding/json"
	"errors"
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
	Rule       string `json:"rule,omitempty"       jsonschema:"Keep only findings whose rule id matches, as F401 or as the answers print it, ruff:F401 (omit for all rules)"`
	Severity   string `json:"severity,omitempty"   jsonschema:"Keep only findings of this severity: error, warning, note (omit for all)"`
	Limit      int    `json:"limit,omitempty"      jsonschema:"Maximum findings to list in detail; the by-rule summary always counts all matches (default 100)"`

	IncludeAccepted bool `json:"include_accepted,omitempty" jsonschema:"Also list the findings that are already accepted by the baseline (default: only what is new, plus how many are accepted)"`
	given           executor.Given
}

func RegisterFindings(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: executor.RunsProjectCode(),
		Name:        "gavel_findings",
		Description: "List the findings that are new for the quality gate that CI uses, across a project, in one call: a by-rule summary plus a flat file:line list, and how many findings are already accepted by the baseline (include_accepted: true lists those too). Without a baseline to compare with, everything counts as new and the answer says so. Runs gavel lint (findings only, no coverage). Bazel runs code of the workspace to answer. Filter by project, rule, or severity. Use it for what gavel_judge cuts off after 50.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input FindingsInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runFindings(ctx, cli, input)), nil, nil
	})
}

func runFindings(ctx context.Context, cli *executor.CLI, input FindingsInput) (string, error) {
	if refusal := input.given.Refusal(); refusal != "" {
		return "", errors.New(refusal)
	}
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

	return saySkipped(resp.Skipped, len(resp.Projects) > 0, findingsAnswer(resp, input)), nil
}

func findingsAnswer(resp lintResponse, input FindingsInput) string {
	notes := notesAndAgainst(notesOfLint(resp))
	hasNotes := notesBlock(notesOfLint(resp)) != ""
	incomplete := incompleteIn(notesOfLint(resp))
	unlooked := projectsNobodyLooked(resp)
	found := filterFindings(resp, input.Rule, input.Severity)
	filtered := input.Rule != "" || input.Severity != ""
	if len(found.all()) == 0 {
		if countFindings(resp) > 0 && filtered {
			return notes + noNewMatchAnswer(input, 0, len(filterFindings(resp, "", "").fresh)) + "\n"
		}
		if incomplete {
			return notes + "No finding was reported by the part of the analysis that ran.\n"
		}
		if len(unlooked) == len(resp.Projects) && hasNotes {
			return notes
		}
		return notes + noFindingsAnswer(resp)
	}
	if len(found.fresh) == 0 && !input.IncludeAccepted {
		if filtered {
			return notes + noNewMatchAnswer(input, len(found.accepted), len(filterFindings(resp, "", "").fresh)) + "\n"
		}
		return notes + fmt.Sprintf("No new findings (%d already accepted)%s.\n", len(found.accepted), byThePartThatRan(incomplete))
	}

	sortFindingsByPlace(found.fresh)
	sortFindingsByPlace(found.accepted)

	limit := input.Limit
	if limit <= 0 {
		limit = defaultFindingsLimit
	}
	return notes + renderFindings(found, input.IncludeAccepted, limit)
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

func noFindingsAnswer(resp lintResponse) string {
	judged := judgedNames(resp)
	switch {
	case len(judged) == len(resp.Projects):
		return "No findings."
	case len(judged) == 0:
		return ""
	}
	return "No findings in " + strings.Join(judged, ", ") + ".\n"
}

func judgedNames(resp lintResponse) []string {
	var names []string
	for _, project := range resp.Projects {
		if project.judged() {
			names = append(names, project.Name)
		}
	}
	return names
}

func countFindings(resp lintResponse) int {
	total := 0
	for _, project := range resp.Projects {
		total += len(project.Findings)
	}
	return total
}

func noNewMatchAnswer(input FindingsInput, accepted, freshWithoutFilter int) string {
	var filters []string
	if input.Rule != "" {
		filters = append(filters, fmt.Sprintf("rule %q", input.Rule))
	}
	if input.Severity != "" {
		filters = append(filters, fmt.Sprintf("severity %q", input.Severity))
	}
	filter := "filters"
	if len(filters) == 1 {
		filter = "filter"
	}
	return fmt.Sprintf("No new finding matches %s (%d already accepted; %d new without the %s).", strings.Join(filters, " and "), accepted, freshWithoutFilter, filter)
}

type sortedFindings struct {
	fresh      []lintFinding
	accepted   []lintFinding
	uncompared []string
	elsewhere  []lintFinding
}

func (found sortedFindings) all() []lintFinding {
	return append(append([]lintFinding(nil), found.fresh...), found.accepted...)
}

func filterFindings(resp lintResponse, rule, severity string) sortedFindings {
	var found sortedFindings
	for _, project := range resp.Projects {
		uncompared := !project.compared()
		for _, finding := range project.Findings {
			if rule != "" && finding.RuleID != rule && finding.Tool+":"+finding.RuleID != rule {
				continue
			}
			if severity != "" && finding.Severity != severity {
				continue
			}
			if uncompared && !slices.Contains(found.uncompared, project.Name) {
				found.uncompared = append(found.uncompared, project.Name)
			}
			found.keep(project.Name, finding)
		}
	}
	return found
}

func (found *sortedFindings) keep(project string, finding lintFinding) {
	bucket := &found.fresh
	if finding.accepted() {
		bucket = &found.accepted
	}
	if finding.Fingerprint != "" {
		if position := slices.IndexFunc(*bucket, func(seen lintFinding) bool { return seen.Fingerprint == finding.Fingerprint }); position >= 0 {
			if !slices.Contains((*bucket)[position].projects, project) {
				(*bucket)[position].projects = append((*bucket)[position].projects, project)
			}
			return
		}
	}
	finding.projects = []string{project}
	*bucket = append(*bucket, finding)
}

func renderFindings(found sortedFindings, includeAccepted bool, limit int) string {
	var builder strings.Builder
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
	fmt.Fprintf(builder, "  %s [%s] %s (%s:%s)", found.place(), found.Severity, found.Message, found.Tool, found.RuleID)
	writeProjects(builder, found)
	builder.WriteString(" [already accepted]\n")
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
