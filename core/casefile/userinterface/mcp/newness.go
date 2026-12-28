package mcp

import (
	"fmt"
	"sort"
	"strings"
)

const statusAccepted = "existing"

func (f lintFinding) accepted() bool { return f.Status == statusAccepted }

func (v judgeViolation) accepted() bool { return v.Status == statusAccepted }

func plural(count int, singular string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}
	return fmt.Sprintf("%d %ss", count, singular)
}

type newness struct {
	compared           bool
	newFindings        []lintFinding
	acceptedFindings   int
	newViolations      []judgeViolation
	acceptedViolations int
}

func whatIsNew(proj judgeProject) newness {
	result := newness{compared: proj.Delta != nil && proj.Delta.HasPrevious}
	for _, found := range proj.Findings {
		if found.accepted() {
			result.acceptedFindings++
			continue
		}
		result.newFindings = append(result.newFindings, found)
	}
	for _, violation := range proj.Violations {
		if violation.accepted() {
			result.acceptedViolations++
			continue
		}
		result.newViolations = append(result.newViolations, violation)
	}
	if proj.Delta != nil {
		result.acceptedViolations = max(result.acceptedViolations, proj.Delta.ExistingViolations)
	}
	sortFindingsByPlace(result.newFindings)
	return result
}

func sortFindingsByPlace(findings []lintFinding) {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].FilePath != findings[j].FilePath {
			return findings[i].FilePath < findings[j].FilePath
		}
		return findings[i].Line < findings[j].Line
	})
}

func (n newness) any() bool { return len(n.newFindings) > 0 || len(n.newViolations) > 0 }

func (n newness) summary() string {
	if !n.compared {
		return "No baseline to compare with: every finding counts as new."
	}
	return fmt.Sprintf("%s, %s; already accepted: %s, %s.",
		plural(len(n.newFindings), "new finding"), plural(len(n.newViolations), "new architecture violation"),
		plural(n.acceptedFindings, "finding"), plural(n.acceptedViolations, "violation"))
}

func (n newness) writeList(builder *strings.Builder) {
	remaining := maxNewListed
	findings := n.newFindings
	if len(findings) > 0 {
		shown := min(len(findings), remaining)
		fmt.Fprintf(builder, "\nNew findings (%d):\n", len(findings))
		for _, found := range findings[:shown] {
			writeFindingLine(builder, found)
		}
		remaining -= shown
		if hidden := len(findings) - shown; hidden > 0 {
			fmt.Fprintf(builder, "  … %s: gavel_findings lists them all.\n", plural(hidden, "more new finding"))
		}
	}
	violations := n.newViolations
	if len(violations) > 0 {
		shown := min(len(violations), remaining)
		fmt.Fprintf(builder, "\nNew architecture violations (%d):\n", len(violations))
		for _, violation := range violations[:shown] {
			writeViolation(builder, violation)
		}
		if hidden := len(violations) - shown; hidden > 0 {
			fmt.Fprintf(builder, "  … %s: gavel_arch lists them all.\n", plural(hidden, "more new architecture violation"))
		}
	}
}

func writeViolation(builder *strings.Builder, violation judgeViolation) {
	fmt.Fprintf(builder, "  %s: %s\n", violation.Rule, violationPlace(violation.SourcePkg, violation.TargetPkg))
	if violation.Message != "" {
		fmt.Fprintf(builder, "    %s\n", violation.Message)
	}
}

func writeFindingLine(builder *strings.Builder, found lintFinding) {
	fmt.Fprintf(builder, "  %s:%d [%s] %s (%s:%s)", found.FilePath, found.Line, found.Severity, found.Message, found.Tool, found.RuleID)
	if isBridge(found.Provenance) {
		builder.WriteString(" " + bridgeLabel)
	}
	builder.WriteString("\n")
}

func violationPlace(sourcePkg, targetPkg string) string {
	if targetPkg == "" {
		return sourcePkg
	}
	return sourcePkg + " → " + targetPkg
}
