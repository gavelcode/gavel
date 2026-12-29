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
	given      given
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
	if err := input.given.refuse(); err != nil {
		return "", err
	}
	args := judgeArgs(input)

	outcome, err := cli.RunInJSON(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel judge: %w", err)
	}

	return formatJudgeOutput(outcome)
}

type judgeResponse struct {
	Projects []judgeProject   `json:"projects"`
	Skipped  []skippedProject `json:"skipped,omitempty"`
}

type judgeProject struct {
	Name    string `json:"name"`
	Verdict string `json:"verdict"`
	judgement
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
	Notes              []judgeNote         `json:"notes"`
	AnalysisIncomplete bool                `json:"analysis_incomplete"`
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

	FailedForWhatIsNew bool `json:"failed_for_what_is_new"`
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
	HasPrevious               bool   `json:"has_previous"`
	BaselineHasCoverageByFile bool   `json:"baseline_has_coverage_by_file"`
	NewCount                  int    `json:"new_count"`
	FixedCount                *int   `json:"fixed_count"`
	WhyFixedUnknown           string `json:"fixed_unknown_because"`
	NewViolations             int    `json:"new_violations_count"`
	ExistingViolations        int    `json:"existing_violations_count"`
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
	var failedRules []failedRule
	var notJudged []string
	for _, proj := range resp.Projects {
		if !proj.judged() {
			fmt.Fprintf(&builder, "## %s — %s\n\n", proj.Name, verdictNotJudged)
			writeNotes(&builder, proj.Name, proj.Notes)
			notJudged = append(notJudged, proj.Name)
			continue
		}
		icon := verdictPass
		if !finalize.Approves(proj.Verdict) {
			icon = verdictFail
		}
		fmt.Fprintf(&builder, "## %s — %s\n\n", proj.Name, icon)
		writeNotes(&builder, proj.Name, proj.Notes)
		if line := judgedAgainst(proj.judgement); line != "" {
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
		if summary := news.summary(); summary != "" {
			builder.WriteString(summary + "\n")
		}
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
					failedRules = append(failedRules, failedRule{project: proj.Name, ruling: ruling})
				}
			}
		}

		incomplete = incomplete || proj.AnalysisIncomplete

		news.writeList(&builder)
		builder.WriteString("\n")
	}

	if len(notJudged) > 0 {
		fmt.Fprintf(&builder, "%s %s not judged: solve that first (the notes above say why); until then there is no verdict on %s and the work is not finished.\n", strings.Join(notJudged, ", "), wasOrWere(len(notJudged)), pronounFor(len(notJudged)))
	}
	failed := anyUnapproved(judgedOnly(resp.Projects))
	if failed {
		builder.WriteString(failedGateAdvice(anythingNew, failedRules, len(resp.Projects) > 1))
	}
	if incomplete && !failed {
		builder.WriteString("The verdict above comes from an incomplete analysis: do not report the work as finished until it is complete.\n")
	}

	return builder.String(), nil
}

func wasOrWere(count int) string {
	if count > 1 {
		return "were"
	}
	return "was"
}

func pronounFor(count int) string {
	if count > 1 {
		return "them"
	}
	return "it"
}

func judgedOnly(projects []judgeProject) []judgeProject {
	return slices.DeleteFunc(slices.Clone(projects), func(proj judgeProject) bool { return !proj.judged() })
}

func anyUnapproved(projects []judgeProject) bool {
	return slices.ContainsFunc(projects, func(proj judgeProject) bool { return !finalize.Approves(proj.Verdict) })
}

type judgement struct {
	NotJudged string `json:"not_judged,omitempty"`
	JudgedBy  string `json:"judged_by,omitempty"`
	GateFrom  string `json:"gate_from,omitempty"`
	ServerURL string `json:"server_url,omitempty"`
}

func (proj judgement) judged() bool { return proj.NotJudged == "" }

func judgedAgainst(proj judgement) string {
	switch {
	case proj.GateFrom == "none":
		return "Judged without a quality gate: nothing was demanded."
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

type failedRule struct {
	project string
	ruling  judgeRuling
}

func (rule failedRule) named(severalProjects bool) string {
	if severalProjects {
		return rule.ruling.Subtype + " of " + rule.project
	}
	return rule.ruling.Subtype
}

func failedGateAdvice(anythingNew bool, failedRules []failedRule, severalProjects bool) string {
	names := make([]string, 0, len(failedRules))
	var fromNew, fromElsewhere []string
	for _, rule := range failedRules {
		names = append(names, rule.named(severalProjects))
		if rule.ruling.FailedForWhatIsNew {
			fromNew = append(fromNew, rule.named(severalProjects))
		} else {
			fromElsewhere = append(fromElsewhere, rule.named(severalProjects))
		}
	}
	var builder strings.Builder
	builder.WriteString("Quality gate FAILED")
	if len(names) > 0 {
		builder.WriteString(" by " + strings.Join(names, ", "))
	}
	builder.WriteString(".")
	switch {
	case len(fromNew) > 0 && anythingNew:
		fmt.Fprintf(&builder, " Fix everything listed as new above, which is what %s failed for, before saying that the work is finished; findings that are already accepted stay as they are unless you are asked to fix them.", strings.Join(fromNew, ", "))
	case !anythingNew:
		builder.WriteString(" No finding or violation is new: see the rules marked FAIL above.")
	}
	if len(fromElsewhere) > 0 {
		verb, rulings := "does", "its ruling"
		if len(fromElsewhere) > 1 {
			verb, rulings = "do", "their rulings"
		}
		fmt.Fprintf(&builder, " %s %s not fail because of new findings: see %s above.", strings.Join(fromElsewhere, ", "), verb, rulings)
	}
	builder.WriteString("\n")
	return builder.String()
}

func reasonSuffix(outcome executor.Outcome) string {
	if said := outcome.Said(); said != "" && !json.Valid([]byte(said)) {
		return ": " + said
	}
	return ""
}
