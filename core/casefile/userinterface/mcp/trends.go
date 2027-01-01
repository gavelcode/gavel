package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/application/figures"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

const (
	shortSHALength = 7
	hoursPerDay    = 24
)

type TrendsInput struct {
	Gavelspace  string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	Project     string `json:"project"              jsonschema:"Project name (required)"`
	Limit       int    `json:"limit,omitempty"       jsonschema:"Number of recent runs to show (default 10)"`
	Branch      string `json:"branch,omitempty"      jsonschema:"Branch to show (default: the default branch of the project on the server)"`
	AllBranches bool   `json:"all_branches,omitempty" jsonschema:"Show the runs of every branch (not together with branch)"`
	given       executor.Given
}

type trendScope struct {
	Branch      string
	AllBranches bool
}

var openWorld = true

func RegisterTrends(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &openWorld},
		Name:        "gavel_trends",
		Description: "Show quality trends for a project — coverage, findings, and verdict history over recent analysis runs. Needs a Gavel server: server.url of gavel.yaml, or GAVEL_SERVER_URL; the token is GAVEL_TOKEN or server.token of gavel.yaml.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input TrendsInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runTrends(ctx, cli, input)), nil, nil
	})
}

func runTrends(ctx context.Context, cli *executor.CLI, input TrendsInput) (string, error) {
	if refusal := input.given.Refusal(); refusal != "" {
		return "", errors.New(refusal)
	}
	if strings.TrimSpace(input.Project) == "" {
		return "", errors.New("project must not be empty: name the project to show")
	}
	args := []string{"trends", "--project", input.Project}
	limit := input.Limit
	if limit == 0 {
		limit = 10
	}
	args = append(args, "--limit="+strconv.Itoa(limit))
	if input.Branch != "" {
		args = append(args, "--branch", input.Branch)
	}
	if input.AllBranches {
		args = append(args, "--all-branches")
	}

	outcome, err := cli.RunInJSON(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel trends: %w", err)
	}

	output := []byte(outcome.Stdout)

	return formatTrendsOutput(output, input.Project, trendScope{Branch: input.Branch, AllBranches: input.AllBranches})
}

type trendEntry struct {
	CommitSHA        string   `json:"commit_sha"`
	Branch           string   `json:"branch"`
	CoveragePercent  *float64 `json:"coverage_percent,omitempty"`
	TotalFindings    *int     `json:"total_findings"`
	NewFindings      int      `json:"new_findings"`
	ResolvedFindings int      `json:"resolved_findings"`
	VerdictOutcome   string   `json:"verdict_outcome"`
	Approved         bool     `json:"approved"`
	JudgedByGate     bool     `json:"judged_by_gate"`
	CreatedAt        string   `json:"created_at"`
}

func (scope trendScope) heading(entries []trendEntry) string {
	switch {
	case scope.AllBranches:
		return "all branches"
	case scope.Branch != "":
		return "branch: " + scope.Branch
	case len(entries) > 0:
		return "branch: " + entries[0].Branch
	default:
		return "branch: the default branch"
	}
}

type trendSummary struct {
	Runs        int `json:"runs"`
	Passed      int `json:"passed"`
	WithoutGate int `json:"without_gate"`
	Coverage    *struct {
		Latest    float64 `json:"latest"`
		Change    float64 `json:"change"`
		Direction string  `json:"direction"`
	} `json:"coverage"`
	Findings *struct {
		Latest    int    `json:"latest"`
		Change    int    `json:"change"`
		Direction string `json:"direction"`
	} `json:"findings"`
}

type trendsResponse struct {
	Runs    []trendEntry  `json:"runs"`
	Summary *trendSummary `json:"summary"`
	Notes   []string      `json:"notes"`
}

func formatTrendsOutput(data []byte, project string, scope trendScope) (string, error) {
	var resp trendsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse trends output: %w", err)
	}
	entries := resp.Runs

	if len(entries) == 0 {
		hint := "Run `gavel judge --server` to start collecting data."
		if !scope.AllBranches {
			hint = "Use all_branches to see the runs of other branches, or run `gavel judge --server` on this one."
		}
		return fmt.Sprintf("No analysis history found for project %s (%s). %s", project, scope.heading(entries), hint), nil
	}

	branchWidth := len("Branch")
	for _, entry := range entries {
		branchWidth = max(branchWidth, len(entry.Branch))
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "# Trends — %s (last %d runs, %s)\n\n", project, len(entries), scope.heading(entries))
	if scope.AllBranches {
		fmt.Fprintf(&builder, "Commit   | %-*s | Coverage | Findings | New | Fixed | Verdict | When\n", branchWidth, "Branch")
		builder.WriteString("---------|-" + strings.Repeat("-", branchWidth) + "-|----------|----------|-----|-------|---------|-----\n")
	} else {
		builder.WriteString("Commit   | Coverage | Findings | New | Fixed | Verdict | When\n")
		builder.WriteString("---------|----------|----------|-----|-------|---------|-----\n")
	}

	for _, entry := range entries {
		cov := "  —"
		if entry.CoveragePercent != nil {
			cov = figures.Figure(*entry.CoveragePercent).Text()
		}
		sha := entry.CommitSHA
		if len(sha) > shortSHALength {
			sha = sha[:shortSHALength]
		}
		if scope.AllBranches {
			fmt.Fprintf(&builder, "%-8s | %-*s | ", sha, branchWidth, entry.Branch)
		} else {
			fmt.Fprintf(&builder, "%-8s | ", sha)
		}
		fmt.Fprintf(&builder, "%8s | %8s | %3d | %5d | %-7s | %s\n",
			cov, trendFindingsText(entry.TotalFindings), entry.NewFindings, entry.ResolvedFindings,
			trendVerdictText(entry), trendTimeAgo(entry.CreatedAt))
	}

	builder.WriteString("\n")
	for _, note := range resp.Notes {
		builder.WriteString(note + "\n")
	}
	writeTrendSummary(&builder, resp.Summary)
	return builder.String(), nil
}

func writeTrendSummary(builder *strings.Builder, summary *trendSummary) {
	if summary == nil {
		return
	}
	if summary.Coverage != nil {
		fmt.Fprintf(builder, "Coverage: %s (%s %s over %d runs, %s)\n",
			figures.Figure(summary.Coverage.Latest).Text(), figures.Figure(summary.Coverage.Change).Direction().Arrow(), figures.Figure(summary.Coverage.Change).Signed(), summary.Runs, summary.Coverage.Direction)
	}
	if summary.Findings == nil {
		builder.WriteString("Findings: not measured\n")
	} else {
		fmt.Fprintf(builder, "Findings: %d (%s %+d over %d runs, %s)\n",
			summary.Findings.Latest, figures.Figure(float64(summary.Findings.Change)).Direction().Arrow(), summary.Findings.Change, summary.Runs, summary.Findings.Direction)
	}
	builder.WriteString(trendPassRateText(summary) + "\n")
}

const trendNoGateVerdict = "no gate"

func trendVerdictText(entry trendEntry) string {
	if entry.Approved && !entry.JudgedByGate {
		return trendNoGateVerdict
	}
	return entry.VerdictOutcome
}

func trendPassRateText(summary *trendSummary) string {
	judged := summary.Runs - summary.WithoutGate
	switch {
	case judged == 0:
		return "Pass rate: no run was judged by a quality gate"
	case summary.WithoutGate == 0:
		return fmt.Sprintf("Pass rate: %d/%d", summary.Passed, judged)
	case summary.WithoutGate == 1:
		return fmt.Sprintf("Pass rate: %d/%d (1 run was not judged by a quality gate)", summary.Passed, judged)
	default:
		return fmt.Sprintf("Pass rate: %d/%d (%d runs were not judged by a quality gate)", summary.Passed, judged, summary.WithoutGate)
	}
}

func trendTimeAgo(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	dur := time.Since(t)
	switch {
	case dur < time.Minute:
		return "just now"
	case dur < time.Hour:
		return fmt.Sprintf("%dm ago", int(dur.Minutes()))
	case dur < hoursPerDay*time.Hour:
		return fmt.Sprintf("%dh ago", int(dur.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(dur.Hours()/hoursPerDay))
	}
}

func trendFindingsText(count *int) string {
	if count == nil {
		return "—"
	}
	return fmt.Sprint(*count)
}
