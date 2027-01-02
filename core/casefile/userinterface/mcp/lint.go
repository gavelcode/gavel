package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

type LintFileInput struct {
	Gavelspace string `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	File       string `json:"file"                 jsonschema:"Path of the file, relative to the workspace root or absolute; it must exist inside the workspace"`
	Project    string `json:"project,omitempty"     jsonschema:"Project name (analyzes all projects if omitted)"`

	IncludeAccepted bool `json:"include_accepted,omitempty" jsonschema:"Also list the findings of the file that are already accepted by the baseline (default: only what is new, plus how many are accepted)"`
	given           executor.Given
}

func RegisterLintFile(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: executor.RunsProjectCode(),
		Name:        "gavel_lint_file",
		Description: "Call it after changing a file. Returns the findings of that file and the architecture violations of its package that are new for the quality gate that CI uses, plus how many findings are already accepted by the baseline (include_accepted: true lists those too); fix what is new. Circles between layers are only looked for by gavel_judge and gavel_arch, not here. Without a baseline to compare with, everything counts as new and the answer says so. Runs gavel lint on the target that owns the file (no tests, no coverage). Bazel runs code of the workspace to answer. A path outside the workspace, or of a file that does not exist, is an error. gavel_judge is the verdict for the whole project.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input LintFileInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runLintFile(ctx, cli, input)), nil, nil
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

	projects []string
}

const bridgeLabel = "[" + evidencedto.BridgeLabel + "]"

func isBridge(provenance string) bool { return evidencedto.IsBridge(provenance) }

type lintResponse struct {
	Projects       []lintProject    `json:"projects"`
	NoTargetBuilds *noTargetBuilds  `json:"no_target_builds,omitempty"`
	NobodyAnalyses *noTargetBuilds  `json:"nobody_analyses,omitempty"`
	Skipped        []skippedProject `json:"skipped,omitempty"`
}

type noTargetBuilds struct {
	File    string `json:"file"`
	Message string `json:"message"`
}

type lintProject struct {
	judgement
	Name               string           `json:"name"`
	TargetFile         string           `json:"target_file,omitempty"`
	Delta              *judgeDelta      `json:"delta,omitempty"`
	Newness            judgeNewness     `json:"newness"`
	NobodyLooked       bool             `json:"nobody_looked,omitempty"`
	Findings           []lintFinding    `json:"findings"`
	Violations         []judgeViolation `json:"violations,omitempty"`
	Notes              []judgeNote      `json:"notes"`
	AnalysisIncomplete bool             `json:"analysis_incomplete"`
}

func (project lintProject) nobodyLooked() bool {
	return project.NobodyLooked
}

func (project lintProject) compared() bool { return project.Newness.FindingsCompared }

func lintFileArgs(input LintFileInput) []string {
	args := []string{"lint", "--no-baseline-update", "--target-file", input.File}
	if input.Project != "" {
		args = append(args, "--project", input.Project)
	}
	return args
}

func runLintFile(ctx context.Context, cli *executor.CLI, input LintFileInput) (string, error) {
	if refusal := input.given.Refusal(); refusal != "" {
		return "", errors.New(refusal)
	}
	if strings.TrimSpace(input.File) == "" {
		return "", errors.New("file must not be empty: name the file that changed, relative to the workspace root")
	}
	outcome, err := cli.RunInJSON(ctx, input.Gavelspace, lintFileArgs(input)...)
	if err != nil {
		return "", fmt.Errorf("execute gavel lint: %w", err)
	}
	output := []byte(outcome.Stdout)

	var resp lintResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", fmt.Errorf("parse lint output: %w", err)
	}
	if resp.NoTargetBuilds != nil {
		return resp.NoTargetBuilds.Message, nil
	}
	if resp.NobodyAnalyses != nil {
		return resp.NobodyAnalyses.Message, nil
	}

	file := input.File
	unlooked := len(resp.Projects) > 0
	var found sortedFindings
	var violations packageViolations
	for _, project := range resp.Projects {
		if !project.judged() {
			continue
		}
		target := project.TargetFile
		if target == "" {
			target = path.Clean(filepath.ToSlash(input.File))
		}
		file = target
		unlooked = unlooked && project.nobodyLooked()
		violations.add(project, path.Dir(target), target)
		for _, finding := range project.Findings {
			if finding.FilePath != target {
				if !finding.accepted() {
					found.elsewhere = append(found.elsewhere, finding)
				}
				continue
			}
			if !project.compared() && !slices.Contains(found.uncompared, project.Name) {
				found.uncompared = append(found.uncompared, project.Name)
			}
			found.keep(project.Name, finding)
		}
	}
	answer := renderFileFindings(file, found, violations, input.IncludeAccepted, notesAndAgainst(notesOfLint(resp)), incompleteIn(notesOfLint(resp)), unlooked)
	return saySkipped(resp.Skipped, len(resp.Projects) > 0, answer), nil
}

type packageViolations struct {
	fresh      []violationGroup
	accepted   int
	uncompared []string
}

func (found *packageViolations) add(project lintProject, folder, file string) {
	found.accepted += project.Newness.AcceptedViolations
	var inPackage []judgeViolation
	for _, violation := range project.Violations {
		if violation.SourcePkg == folder {
			inPackage = append(inPackage, violation)
		}
	}
	for _, group := range groupViolations(inPackage) {
		if !project.Newness.ViolationsCompared && !slices.Contains(found.uncompared, project.Name) {
			found.uncompared = append(found.uncompared, project.Name)
		}
		found.keep(group.aboutFirst(file))
	}
}

func (found *packageViolations) keep(group violationGroup) {
	position := slices.IndexFunc(found.fresh, func(seen violationGroup) bool { return seen.id == group.id })
	if position < 0 {
		found.fresh = append(found.fresh, group)
		return
	}
	for _, message := range group.messages {
		if !slices.Contains(found.fresh[position].messages, message) {
			found.fresh[position].messages = append(found.fresh[position].messages, message)
		}
	}
}

func renderFileFindings(file string, found sortedFindings, violations packageViolations, includeAccepted bool, notes string, incomplete, unlooked bool) string {
	sortFindingsByPlace(found.fresh)
	sortFindingsByPlace(found.accepted)
	var builder strings.Builder
	builder.WriteString(notes)
	nothingFound := len(found.fresh) == 0 && len(found.accepted) == 0
	switch {
	case nothingFound && len(violations.fresh) == 0 && incomplete:
		fmt.Fprintf(&builder, "Nothing was reported for %s by the part of the analysis that ran.\n", file)
	case nothingFound && len(violations.fresh) == 0 && unlooked:
	case nothingFound && len(violations.fresh) == 0:
		fmt.Fprintf(&builder, "No findings in %s", file)
	case len(found.fresh) == 0:
		builder.WriteString(noNewFindings(file, found, includeAccepted, incomplete))
	default:
		builder.WriteString(newFindings(file, found))
	}
	builder.WriteString(acceptedFindings(found, includeAccepted))
	if len(violations.fresh) > 0 {
		title := "New architecture violations of its package"
		if len(violations.uncompared) > 0 && violations.accepted == 0 {
			title = "Architecture violations of its package"
		}
		startBlock(&builder)
		fmt.Fprintf(&builder, "%s (%d):\n", title, len(violations.fresh))
		for _, violation := range violations.fresh {
			writeViolation(&builder, violation)
		}
	}
	if violations.accepted > 0 {
		startBlock(&builder)
		fmt.Fprintf(&builder, "%s of its target already accepted.\n", plural(violations.accepted, "architecture violation"))
	}
	if len(found.elsewhere) > 0 {
		startBlock(&builder)
		fmt.Fprintf(&builder, "%s in other files of the same target: %s.\n", plural(len(found.elsewhere), "new finding"), strings.Join(filesOf(found.elsewhere), ", "))
	}
	return builder.String()
}

func noNewFindings(file string, found sortedFindings, includeAccepted, incomplete bool) string {
	if len(found.accepted) == 0 {
		return fmt.Sprintf("No new findings in %s%s", file, byThePartThatRan(incomplete))
	}
	text := fmt.Sprintf("No new findings in %s (%d already accepted)%s", file, len(found.accepted), byThePartThatRan(incomplete))
	if includeAccepted {
		text += ":\n"
	}
	return text
}

func newFindings(file string, found sortedFindings) string {
	var builder strings.Builder
	title := "New findings in"
	if len(found.uncompared) > 0 && len(found.accepted) == 0 {
		title = "Findings in"
	}
	fmt.Fprintf(&builder, "# %s %s (%d)\n\n", title, file, len(found.fresh))
	for _, finding := range found.fresh {
		fmt.Fprintf(&builder, "%s[%s] %s (%s:%s)", linePrefix(finding.Line), finding.Severity, finding.Message, finding.Tool, finding.RuleID)
		if isBridge(finding.Provenance) {
			builder.WriteString(" " + bridgeLabel)
		}
		writeProjects(&builder, finding)
		builder.WriteString("\n")
	}
	return builder.String()
}

func acceptedFindings(found sortedFindings, includeAccepted bool) string {
	var builder strings.Builder
	switch {
	case len(found.accepted) > 0 && includeAccepted:
		if len(found.fresh) > 0 {
			fmt.Fprintf(&builder, "\nAlready accepted (%d):\n", len(found.accepted))
		}
		for _, finding := range found.accepted {
			fmt.Fprintf(&builder, "%s[%s] %s (%s:%s)", linePrefix(finding.Line), finding.Severity, finding.Message, finding.Tool, finding.RuleID)
			writeProjects(&builder, finding)
			builder.WriteString(" [already accepted]\n")
		}
	case len(found.accepted) > 0 && len(found.fresh) > 0:
		fmt.Fprintf(&builder, "\n%d already accepted; include_accepted: true lists them.\n", len(found.accepted))
	}
	return builder.String()
}

func startBlock(builder *strings.Builder) {
	if !strings.HasSuffix(builder.String(), "\n") {
		builder.WriteString("\n")
	}
	builder.WriteString("\n")
}

func linePrefix(line int) string {
	if line == 0 {
		return ""
	}
	return fmt.Sprintf("Line %d: ", line)
}

func filesOf(findings []lintFinding) []string {
	var files []string
	for _, finding := range findings {
		if !slices.Contains(files, finding.FilePath) {
			files = append(files, finding.FilePath)
		}
	}
	slices.Sort(files)
	return files
}
