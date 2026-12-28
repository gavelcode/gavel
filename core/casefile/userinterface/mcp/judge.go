package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/platform/application/figures"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type JudgeInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	Project    string `json:"project,omitempty"    jsonschema:"Analyze only this project (omit for all projects)"`
}

func RegisterJudge(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "gavel_judge",
		Description: "Run the analyzers and the quality gate that CI uses, and say whether the work can be called finished. Returns the verdict, what it was judged against, the rules one by one, and the list of what is new (findings and architecture violations, with file and line) at most 50. Call it before saying that the work is finished and fix everything it lists as new; findings that are already accepted stay as they are. Nothing is stored or sent. Slow: it runs the tests; use gavel_lint_file after each edit.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, req *mcp.CallToolRequest, input JudgeInput) (*mcp.CallToolResult, any, error) {
		result, err := runJudge(ctx, cli, input)
		if err != nil {
			errResult := &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
			return errResult, nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: result}}}, nil, nil
	})
}

func judgeArgs(input JudgeInput) []string {
	args := []string{"judge", "--dry-run"}
	if input.Project != "" {
		args = append(args, "--project", input.Project)
	}
	return args
}

func runJudge(ctx context.Context, cli *executor.CLI, input JudgeInput) (string, error) {
	args := judgeArgs(input)

	outcome, err := cli.RunInJSON(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel judge: %w", err)
	}

	return formatJudgeOutput(outcome)
}

type judgeResponse struct {
	Projects []judgeProject `json:"projects"`
}

type judgeProject struct {
	Name               string              `json:"name"`
	Verdict            string              `json:"verdict"`
	JudgedBy           string              `json:"judged_by,omitempty"`
	GateFrom           string              `json:"gate_from,omitempty"`
	ServerURL          string              `json:"server_url,omitempty"`
	TargetFile         string              `json:"target_file,omitempty"`
	FindingsCount      int                 `json:"findings_count"`
	ViolationsCount    int                 `json:"violations_count"`
	Newness            judgeNewness        `json:"newness"`
	CoveragePercent    *float64            `json:"coverage_percent,omitempty"`
	CoverageByFile     []judgeFileCoverage `json:"coverage_by_file,omitempty"`
	CoverageTree       *judgeCoverageNode  `json:"coverage_tree,omitempty"`
	Rulings            []judgeRuling       `json:"rulings"`
	Findings           []lintFinding       `json:"findings,omitempty"`
	Violations         []judgeViolation    `json:"violations,omitempty"`
	Delta              *judgeDelta         `json:"delta,omitempty"`
	ToolFailures       []judgeToolFailure  `json:"tool_failures,omitempty"`
	CoverageWarning    string              `json:"coverage_warning,omitempty"`
	CoverageIncomplete bool                `json:"coverage_incomplete,omitempty"`
	BuildWarning       string              `json:"build_warning,omitempty"`
}

type judgeToolFailure struct {
	Tool       string `json:"tool"`
	Reason     string `json:"reason"`
	Degraded   bool   `json:"degraded"`
	Provenance string `json:"provenance"`
}

type judgeCoverageNode struct {
	Path         string              `json:"path"`
	CoveredLines int                 `json:"covered_lines"`
	TotalLines   int                 `json:"total_lines"`
	Percent      float64             `json:"percent"`
	Children     []judgeCoverageNode `json:"children,omitempty"`
	Files        []judgeCoverageFile `json:"files,omitempty"`
}

type judgeCoverageFile struct {
	Name         string  `json:"name"`
	CoveredLines int     `json:"covered_lines"`
	TotalLines   int     `json:"total_lines"`
	Percent      float64 `json:"percent"`
}

type judgeFileCoverage struct {
	FilePath        string   `json:"file_path"`
	CoveredLines    int      `json:"covered_lines"`
	TotalLines      int      `json:"total_lines"`
	Percent         float64  `json:"percent"`
	Covered         []int    `json:"covered"`
	Uncovered       []int    `json:"uncovered"`
	PreviousPercent *float64 `json:"previous_percent,omitempty"`
	CoverageDelta   *float64 `json:"coverage_delta,omitempty"`
	IsNew           bool     `json:"is_new,omitempty"`
}

type judgeViolation struct {
	ID        string `json:"id"`
	Rule      string `json:"rule"`
	SourcePkg string `json:"source_pkg"`
	TargetPkg string `json:"target_pkg"`
	Message   string `json:"message"`
	Status    string `json:"status,omitempty"`
}

type judgeRuling struct {
	Subtype string `json:"subtype"`
	Passed  bool   `json:"passed"`
	Detail  string `json:"detail"`
	State   string `json:"state"`
}

func (ruling judgeRuling) notEvaluated() bool { return ruling.State == "not_evaluated" }

func (ruling judgeRuling) status() string {
	switch {
	case ruling.notEvaluated():
		return verdictNotEvaluated
	case ruling.Passed:
		return verdictPass
	}
	return verdictFail
}

type judgeDelta struct {
	HasPrevious        bool `json:"has_previous"`
	NewCount           int  `json:"new_count"`
	FixedCount         int  `json:"fixed_count"`
	NewViolations      int  `json:"new_violations_count"`
	ExistingViolations int  `json:"existing_violations_count"`
}

const maxNewListed = 50

func formatJudgeOutput(outcome executor.Outcome) (string, error) {
	var resp judgeResponse
	if err := json.Unmarshal([]byte(outcome.Stdout), &resp); err != nil {
		return "", fmt.Errorf("read the answer of gavel judge: %w", err)
	}
	if len(resp.Projects) == 0 {
		return "", errors.New("gavel judge answered no project: there is no verdict")
	}
	if !anyUnapproved(resp.Projects) && outcome.ExitCode != 0 {
		return "", fmt.Errorf("gavel judge ended with exit status %d although every project is approved, so the verdict is not valid%s", outcome.ExitCode, reasonSuffix(outcome))
	}

	var builder strings.Builder
	anythingNew := false
	incomplete := false
	var failedRules []string
	for _, proj := range resp.Projects {
		icon := verdictPass
		if !finalize.Approves(proj.Verdict) {
			icon = verdictFail
		}
		fmt.Fprintf(&builder, "## %s — %s\n\n", proj.Name, icon)
		if line := judgedAgainst(proj); line != "" {
			builder.WriteString(line + "\n")
		}
		if proj.Newness.absolute() {
			fmt.Fprintf(&builder, "Findings: %d (%s)\n", proj.FindingsCount, notComparedAbsolute)
			if proj.ViolationsCount > 0 {
				fmt.Fprintf(&builder, "Architecture violations: %d (%s)\n", proj.ViolationsCount, notComparedAbsolute)
			}
		} else {
			fmt.Fprintf(&builder, "Findings: %d (%d new)\n", proj.FindingsCount, proj.Newness.NewFindings)
		}
		if !proj.Newness.absolute() && proj.Newness.violations() > 0 {
			fmt.Fprintf(&builder, "Architecture violations: %d (%d new)\n", proj.Newness.violations(), proj.Newness.NewViolations)
		}
		if proj.CoveragePercent != nil {
			fmt.Fprintf(&builder, "Coverage: %s\n", figures.Figure(*proj.CoveragePercent).Text())
		} else {
			builder.WriteString("Coverage: not measured\n")
		}

		news := whatIsNew(proj)
		builder.WriteString(news.summary() + "\n")
		anythingNew = anythingNew || news.counts.anyNew()

		if len(proj.Rulings) > 0 {
			builder.WriteString("\nRulings:\n")
			for _, ruling := range proj.Rulings {
				fmt.Fprintf(&builder, "  %s: %s", ruling.Subtype, ruling.status())
				if ruling.Detail != "" {
					fmt.Fprintf(&builder, " — %s", ruling.Detail)
				}
				builder.WriteString("\n")
				if ruling.status() == verdictFail {
					failedRules = append(failedRules, ruling.Subtype)
				}
			}
		}

		if len(proj.ToolFailures) > 0 {
			incomplete = true
			builder.WriteString("\nAnalysis incomplete — this is not a pass, and an absence of findings does not mean the code is clean.\nTool failures:\n")
			for _, failed := range proj.ToolFailures {
				writeToolFailure(&builder, failed)
			}
		}

		news.writeList(&builder)
		builder.WriteString("\n")
	}

	failed := anyUnapproved(resp.Projects)
	if failed {
		builder.WriteString(failedGateAdvice(anythingNew, failedRules))
	}
	if incomplete && !failed {
		builder.WriteString("The verdict above comes from an incomplete analysis: do not report the work as finished until it is complete.\n")
	}

	return builder.String(), nil
}

func anyUnapproved(projects []judgeProject) bool {
	return slices.ContainsFunc(projects, func(proj judgeProject) bool { return !finalize.Approves(proj.Verdict) })
}

func judgedAgainst(proj judgeProject) string {
	switch {
	case proj.GateFrom == "server":
		sent := " Nothing was sent."
		if proj.JudgedBy == "server" {
			sent = ""
		}
		return "Judged with the quality gate and the baseline of " + proj.ServerURL + ", the ones CI uses." + sent
	case proj.GateFrom == "gavel.yaml" && proj.ServerURL != "":
		return "Judged with the quality gate of gavel.yaml, because " + proj.ServerURL + " has none for this project, and with the baseline of " + proj.ServerURL + ". Nothing was sent."
	case proj.GateFrom == "gavel.yaml":
		return "Judged with the quality gate of gavel.yaml and the baseline in .gavel/baseline."
	}
	return ""
}

func failedGateAdvice(anythingNew bool, failedRules []string) string {
	if anythingNew {
		return "Quality gate FAILED. Fix everything listed as new above before saying that the work is finished; findings that are already accepted stay as they are unless you are asked to fix them.\n"
	}
	return "Quality gate FAILED, and no finding or violation is new: see the rules marked FAIL above (" + strings.Join(failedRules, ", ") + ").\n"
}

func writeToolFailure(builder *strings.Builder, failed judgeToolFailure) {
	label := ""
	switch {
	case isBridge(failed.Provenance):
		label = " " + bridgeLabel
	case failed.Degraded:
		label = " (incomplete)"
	}
	fmt.Fprintf(builder, "  %s%s: %s\n", failed.Tool, label, failed.Reason)
}

func reasonSuffix(outcome executor.Outcome) string {
	if said := outcome.Said(); said != "" && !json.Valid([]byte(said)) {
		return ": " + said
	}
	return ""
}
