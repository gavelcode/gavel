package mcp

import (
	"cmp"
	"fmt"
	"slices"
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

const comparisonAbsolute = "absolute"

const notComparedAbsolute = "not compared: absolute run"

type judgeNewness struct {
	FindingsCompared     bool   `json:"findings_compared"`
	FindingsComparison   string `json:"findings_comparison"`
	NewFindings          int    `json:"new_findings"`
	AcceptedFindings     int    `json:"accepted_findings"`
	ViolationsCompared   bool   `json:"violations_compared"`
	ViolationsComparison string `json:"violations_comparison"`
	NewViolations        int    `json:"new_violations"`
	AcceptedViolations   int    `json:"accepted_violations"`
}

func (counts judgeNewness) absolute() bool {
	return counts.FindingsComparison == comparisonAbsolute || counts.ViolationsComparison == comparisonAbsolute
}

func (counts judgeNewness) compared() bool {
	return counts.FindingsCompared || counts.ViolationsCompared
}

func (counts judgeNewness) anyNew() bool { return counts.NewFindings > 0 || counts.NewViolations > 0 }

func (counts judgeNewness) violations() int { return counts.NewViolations + counts.AcceptedViolations }

type violationGroup struct {
	id        string
	rule      string
	sourcePkg string
	targetPkg string
	messages  []string
}

func groupViolations(violations []judgeViolation) []violationGroup {
	return groupViolationsWhere(violations, false)
}

func groupAcceptedViolations(violations []judgeViolation) []violationGroup {
	return groupViolationsWhere(violations, true)
}

func groupViolationsWhere(violations []judgeViolation, accepted bool) []violationGroup {
	var groups []violationGroup
	index := map[string]int{}
	for _, violation := range violations {
		if violation.accepted() != accepted {
			continue
		}
		key := violation.ID
		if key == "" {
			key = violation.Rule + "\x00" + violation.SourcePkg + "\x00" + violation.TargetPkg
		}
		position, seen := index[key]
		if !seen {
			position = len(groups)
			index[key] = position
			groups = append(groups, violationGroup{id: key, rule: violation.Rule, sourcePkg: violation.SourcePkg, targetPkg: violation.TargetPkg})
		}
		if violation.Message != "" {
			groups[position].messages = append(groups[position].messages, violation.Message)
		}
	}
	return groups
}

func (group violationGroup) aboutFirst(file string) violationGroup {
	base := file
	if slash := strings.LastIndex(file, "/"); slash >= 0 {
		base = file[slash+1:]
	}
	ordered := append([]string(nil), group.messages...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return mentions(ordered[i], file, base) && !mentions(ordered[j], file, base)
	})
	group.messages = ordered
	return group
}

func mentions(message, file, base string) bool {
	return strings.Contains(message, file) || strings.Contains(message, base)
}

type newness struct {
	counts        judgeNewness
	newFindings   []lintFinding
	newViolations []violationGroup
}

func whatIsNew(proj judgeProject) newness {
	result := newness{counts: proj.Newness}
	if proj.Newness.absolute() {
		return result
	}
	result.newViolations = groupViolations(proj.Violations)
	for _, found := range proj.Findings {
		if !found.accepted() {
			result.newFindings = append(result.newFindings, found)
		}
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

func (n newness) summary() string {
	if n.counts.absolute() || !n.counts.compared() {
		return ""
	}
	return fmt.Sprintf("%s, %s; already accepted: %s, %s.",
		plural(n.counts.NewFindings, "new finding"), plural(n.counts.NewViolations, "new architecture violation"),
		acceptedOrUnknown(n.counts.FindingsCompared, n.counts.AcceptedFindings, "finding", "findings"),
		acceptedOrUnknown(n.counts.ViolationsCompared, n.counts.AcceptedViolations, "violation", "violations"))
}

func severityRank(severity string) int {
	switch severity {
	case "error":
		return 0
	case "warning":
		return 1
	}
	return 2
}

func (n newness) mostSeriousListed() (findings []lintFinding, violations []violationGroup) {
	type candidate struct {
		rank      int
		violation int
		finding   int
	}
	var candidates []candidate
	for position, found := range n.newFindings {
		candidates = append(candidates, candidate{rank: severityRank(found.Severity), violation: -1, finding: position})
	}
	for position := range n.newViolations {
		candidates = append(candidates, candidate{rank: severityRank("error"), violation: position, finding: -1})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].rank < candidates[j].rank })
	if len(candidates) > maxNewListed {
		candidates = candidates[:maxNewListed]
	}
	slices.SortFunc(candidates, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(a.finding, b.finding), cmp.Compare(a.violation, b.violation))
	})
	for _, kept := range candidates {
		if kept.finding >= 0 {
			findings = append(findings, n.newFindings[kept.finding])
			continue
		}
		violations = append(violations, n.newViolations[kept.violation])
	}
	return findings, violations
}

func (n newness) writeList(builder *strings.Builder) {
	findings, violations := n.mostSeriousListed()
	if len(n.newFindings) > 0 {
		fmt.Fprintf(builder, "\nNew findings (%d):\n", n.counts.NewFindings)
		for _, found := range findings {
			writeFindingLine(builder, found)
		}
		if hidden := len(n.newFindings) - len(findings); hidden > 0 {
			fmt.Fprintf(builder, "  … %s: gavel_findings lists them all.\n", plural(hidden, "more new finding"))
		}
	}
	if len(n.newViolations) > 0 {
		fmt.Fprintf(builder, "\nNew architecture violations (%d):\n", n.counts.NewViolations)
		for _, violation := range violations {
			writeViolation(builder, violation)
		}
		if hidden := len(n.newViolations) - len(violations); hidden > 0 {
			fmt.Fprintf(builder, "  … %s: gavel_arch lists them all.\n", plural(hidden, "more new architecture violation"))
		}
	}
}

func writeViolation(builder *strings.Builder, violation violationGroup) {
	fmt.Fprintf(builder, "  %s: %s\n", violation.rule, violationPlace(violation.sourcePkg, violation.targetPkg))
	for _, message := range violation.messages {
		fmt.Fprintf(builder, "    %s\n", message)
	}
}

func writeFindingLine(builder *strings.Builder, found lintFinding) {
	fmt.Fprintf(builder, "  %s [%s] %s (%s:%s)", found.place(), found.Severity, found.Message, found.Tool, found.RuleID)
	if isBridge(found.Provenance) {
		builder.WriteString(" " + bridgeLabel)
	}
	writeProjects(builder, found)
	builder.WriteString("\n")
}

func writeProjects(builder *strings.Builder, found lintFinding) {
	if len(found.projects) > 1 {
		fmt.Fprintf(builder, " [in %s]", strings.Join(found.projects, ", "))
	}
}

func (f lintFinding) place() string {
	if f.Line == 0 {
		return f.FilePath
	}
	return fmt.Sprintf("%s:%d", f.FilePath, f.Line)
}

func violationPlace(sourcePkg, targetPkg string) string {
	if targetPkg == "" {
		return sourcePkg
	}
	return sourcePkg + " → " + targetPkg
}

func acceptedOrUnknown(known bool, count int, singular, pluralName string) string {
	if !known {
		return pluralName + " unknown"
	}
	return plural(count, singular)
}
