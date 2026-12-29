package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/application/figures"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

const (
	verdictPass         = "PASS"
	verdictNotEvaluated = "NOT EVALUATED"
	verdictNotJudged    = "NOT JUDGED"
	verdictFail         = "FAIL"
	statusNew           = "new"
	statusNewLabel      = "NEW"
)

type CoverageInput struct {
	Gavelspace string   `json:"gavelspace,omitempty" jsonschema:"Absolute path to a gavelspace directory (omit to use the directory where Claude Code is running)"`
	Project    string   `json:"project,omitempty"    jsonschema:"Project name (analyzes all projects if omitted)"`
	Files      []string `json:"files,omitempty"      jsonschema:"Filter the per-file breakdown to these file paths (relative to workspace root). When set, uncovered line ranges are listed for each file."`
	Packages   []string `json:"packages,omitempty"   jsonschema:"Filter the per-file breakdown to whole package trees (relative to workspace root). A trailing '/...' matches the package and its subpackages; without it, only files directly in that package. Mutually exclusive with 'files'. Same output as 'files', with uncovered line ranges."`
	Diff       bool     `json:"diff,omitempty"       jsonschema:"Show per-file coverage change since the last green baseline (only files whose coverage moved, plus files with no baseline marked '(new)'). Reports 'No previous baseline' on the first run."`
}

func RegisterCoverage(server *mcp.Server, cli *executor.CLI) {
	mcp.AddTool(server, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Name:        "gavel_coverage",
		Description: "Get code coverage for a project. Runs a full analysis and reports the overall percentage plus a per-file breakdown. Pass 'files' to focus on specific files and see their uncovered line ranges.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input CoverageInput) (*mcp.CallToolResult, any, error) {
		return executor.Answer(runCoverage(ctx, cli, input)), nil, nil
	})
}

func runCoverage(ctx context.Context, cli *executor.CLI, input CoverageInput) (string, error) {
	if err := validateCoverageInput(input); err != nil {
		return "", err
	}

	args := []string{"judge", "--dry-run"}
	if input.Project != "" {
		args = append(args, "--project", input.Project)
	}

	outcome, err := cli.RunInJSON(ctx, input.Gavelspace, args...)
	if err != nil {
		return "", fmt.Errorf("execute gavel judge: %w", err)
	}

	output := []byte(outcome.Stdout)

	var resp judgeResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", fmt.Errorf("parse judge output: %w", err)
	}

	files, err := askedFiles(resp, input)
	if err != nil {
		return "", err
	}
	if input.Diff {
		return formatCoverageDiff(resp, files), nil
	}
	if nothingMeasured(resp) {
		return formatCoverage(resp, nil), nil
	}
	return formatCoverage(resp, files), nil
}

func askedFiles(resp judgeResponse, input CoverageInput) ([]string, error) {
	if nothingMeasured(resp) {
		return nil, nil
	}
	unmeasured := slices.ContainsFunc(resp.Projects, func(proj judgeProject) bool { return proj.CoveragePercent == nil })
	if len(input.Files) > 0 {
		if err := checkFiles(resp, input.Files); err != nil && !unmeasured {
			return nil, err
		}
		return input.Files, nil
	}
	if len(input.Packages) > 0 {
		files, err := resolvePackages(resp, input.Packages)
		if err != nil && !unmeasured {
			return nil, err
		}
		return files, nil
	}
	return nil, nil
}

func nothingMeasured(resp judgeResponse) bool {
	return !slices.ContainsFunc(resp.Projects, func(proj judgeProject) bool { return proj.CoveragePercent != nil })
}

func formatCoverageDiff(resp judgeResponse, files []string) string {
	var builder strings.Builder
	for _, proj := range resp.Projects {
		fmt.Fprintf(&builder, "## %s\n", proj.Name)
		writeNotes(&builder, proj.Name, proj.Notes)
		if !proj.judged() {
			builder.WriteString("\n")
			continue
		}
		if line := judgedAgainst(proj.judgement); line != "" {
			builder.WriteString(line + "\n")
		}
		builder.WriteString(coverageLine(proj))
		if proj.Delta == nil || !proj.Delta.HasPrevious {
			builder.WriteString("No previous baseline to diff against.\n\n")
			continue
		}
		writeCoverageDiff(&builder, proj, files)
		builder.WriteString("\n")
	}
	return builder.String()
}

func writeCoverageDiff(builder *strings.Builder, proj judgeProject, files []string) {
	if len(proj.CoverageByFile) == 0 {
		builder.WriteString("This run has no coverage by file, so no file could be compared.\n")
		return
	}
	if !proj.Delta.BaselineHasCoverageByFile {
		builder.WriteString("The baseline has no coverage by file, so no file could be compared.\n")
		return
	}
	wanted := fileFilter(files)
	var changed bool
	for _, file := range proj.CoverageByFile {
		if wanted != nil && !wanted[file.FilePath] {
			continue
		}
		switch {
		case file.IsNew:
			fmt.Fprintf(builder, "  %s — %s (new)\n", file.FilePath, figures.Figure(file.Percent).Text())
			changed = true
		case file.CoverageDelta != nil && *file.CoverageDelta != 0 && file.PreviousPercent != nil:
			fmt.Fprintf(builder, "  %s — %s (%s from baseline %s)\n", file.FilePath, figures.Figure(file.Percent).Text(), figures.Figure(*file.CoverageDelta).Signed(), figures.Figure(*file.PreviousPercent).Text())
			changed = true
		}
	}
	if !changed {
		builder.WriteString("No coverage changes since baseline.\n")
	}
}

func validateCoverageInput(input CoverageInput) error {
	if len(input.Packages) > 0 && len(input.Files) > 0 {
		return fmt.Errorf("'packages' and 'files' are mutually exclusive; pass only one")
	}
	return nil
}

func checkFiles(resp judgeResponse, files []string) error {
	covered := make(map[string]bool)
	for _, proj := range resp.Projects {
		for _, fc := range proj.CoverageByFile {
			covered[fc.FilePath] = true
		}
	}
	for _, file := range files {
		if !covered[file] {
			return fmt.Errorf("no coverage data for file %q (typo, no production code, or outside the analyzed project?)", file)
		}
	}
	return nil
}

func resolvePackages(resp judgeResponse, packages []string) ([]string, error) {
	var coveredPaths []string
	for _, proj := range resp.Projects {
		for _, fc := range proj.CoverageByFile {
			coveredPaths = append(coveredPaths, fc.FilePath)
		}
	}

	matched := make(map[string]bool)
	for _, pkg := range packages {
		var found bool
		for _, filePath := range coveredPaths {
			if packageMatches(pkg, filePath) {
				matched[filePath] = true
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("no coverage data for package %q (typo, no production code, or outside the analyzed project?)", pkg)
		}
	}

	files := make([]string, 0, len(matched))
	for filePath := range matched {
		files = append(files, filePath)
	}
	sort.Strings(files)
	return files, nil
}

func packageMatches(pkg, filePath string) bool {
	if strings.HasSuffix(pkg, "/...") {
		base := strings.TrimSuffix(pkg, "...")
		return strings.HasPrefix(filePath, base)
	}
	return path.Dir(filePath) == pkg
}

func formatCoverage(resp judgeResponse, files []string) string {
	var builder strings.Builder
	for _, proj := range resp.Projects {
		fmt.Fprintf(&builder, "## %s\n", proj.Name)
		writeNotes(&builder, proj.Name, proj.Notes)
		if !proj.judged() {
			builder.WriteString("\n")
			continue
		}
		builder.WriteString(coverageLine(proj))
		for _, ruling := range proj.Rulings {
			if strings.Contains(ruling.Subtype, "coverage") {
				fmt.Fprintf(&builder, "Rule %s: %s — %s\n", ruling.Subtype, ruling.status(), ruling.Detail)
			}
		}
		if len(files) > 0 {
			writeFileBreakdown(&builder, proj.CoverageByFile, files)
		} else if proj.CoverageTree != nil {
			writeCoverageTree(&builder, proj.CoverageTree, 0)
		} else {
			writeFileBreakdown(&builder, proj.CoverageByFile, nil)
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

func coverageLine(proj judgeProject) string {
	if proj.CoveragePercent != nil {
		return "Coverage: " + figures.Figure(*proj.CoveragePercent).Text() + "\n"
	}
	return "Coverage: not measured\n"
}

func writeCoverageTree(builder *strings.Builder, node *judgeCoverageNode, depth int) {
	indent := strings.Repeat("  ", depth)
	for _, child := range node.Children {
		fmt.Fprintf(builder, "%s%s/ — %s (%d/%d)\n", indent, child.Path, figures.Figure(child.Percent).Text(), child.CoveredLines, child.TotalLines)
		for _, f := range child.Files {
			fmt.Fprintf(builder, "%s  %s — %s (%d/%d)\n", indent, f.Name, figures.Figure(f.Percent).Text(), f.CoveredLines, f.TotalLines)
		}
		writeCoverageTree(builder, &child, depth+1)
	}
}

func writeFileBreakdown(builder *strings.Builder, byFile []judgeFileCoverage, filter []string) {
	wanted := fileFilter(filter)
	var rows []judgeFileCoverage
	for _, fc := range byFile {
		if wanted != nil && !wanted[fc.FilePath] {
			continue
		}
		rows = append(rows, fc)
	}
	if len(rows) == 0 {
		return
	}

	builder.WriteString("\nBy file:\n")
	for _, fc := range rows {
		fmt.Fprintf(builder, "  %s — %s (%d/%d)", fc.FilePath, figures.Figure(fc.Percent).Text(), fc.CoveredLines, fc.TotalLines)
		if wanted != nil && len(fc.Uncovered) > 0 {
			builder.WriteString(", uncovered: ")
			builder.WriteString(compressRanges(fc.Uncovered))
		}
		builder.WriteString("\n")
	}
}

func fileFilter(filter []string) map[string]bool {
	if len(filter) == 0 {
		return nil
	}
	set := make(map[string]bool, len(filter))
	for _, f := range filter {
		set[f] = true
	}
	return set
}

func compressRanges(lines []int) string {
	if len(lines) == 0 {
		return ""
	}
	var parts []string
	start, prev := lines[0], lines[0]
	flush := func() {
		if start == prev {
			parts = append(parts, strconv.Itoa(start))
			return
		}
		parts = append(parts, fmt.Sprintf("%d-%d", start, prev))
	}
	for _, line := range lines[1:] {
		if line == prev+1 {
			prev = line
			continue
		}
		flush()
		start, prev = line, line
	}
	flush()
	return strings.Join(parts, ", ")
}
