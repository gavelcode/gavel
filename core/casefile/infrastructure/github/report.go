package github

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/platform/domain/percent"
)

const (
	levelFailure = "failure"
	levelWarning = "warning"
	levelNotice  = "notice"

	severityError   = "error"
	severityWarning = "warning"
	noFigure        = "—"
	minGitHubLine   = 1

	maxSummaryBytes           = 65535
	maxCommentBytes           = 65536
	maxAnnotationMessageBytes = 65536
	maxAnnotationTitleBytes   = 255
)

type checkRun struct {
	name        string
	headSHA     string
	conclusion  string
	title       string
	summary     string
	annotations []annotationData
}

func checkRunOf(report reportchecks.Report) checkRun {
	annotations := make([]annotationData, 0, len(report.Findings))
	for _, finding := range report.Findings {
		line := max(finding.Line, minGitHubLine)
		annotations = append(annotations, annotationData{
			Path:            finding.Path,
			StartLine:       line,
			EndLine:         line,
			AnnotationLevel: levelOf(finding.Severity),
			Title:           truncated(findingTitle(finding), maxAnnotationTitleBytes),
			Message:         truncated(findingMessage(finding), maxAnnotationMessageBytes),
		})
	}
	return checkRun{
		name:        report.Name,
		headSHA:     report.HeadSHA,
		conclusion:  report.Conclusion,
		title:       titleOf(report),
		summary:     summaryOf(report, maxSummaryBytes),
		annotations: annotations,
	}
}

func titleOf(report reportchecks.Report) string {
	if unjudged := countNotJudged(report.Projects); unjudged > 0 {
		return fmt.Sprintf("Gavel: %d %s could not be judged", unjudged, pluralOf(unjudged, "project"))
	}
	if report.Conclusion == reportchecks.ConclusionFailure {
		if len(report.Unreadable) > 0 && !anyFailed(report.Projects) {
			return "Gavel: a verdict could not be read"
		}
		return "Gavel: quality gate failed"
	}
	if anyIncomplete(report.Projects) {
		return "Gavel: quality gate passed, analysis incomplete"
	}
	return "Gavel: quality gate passed"
}

func countNotJudged(projects []reportchecks.Project) int {
	count := 0
	for _, project := range projects {
		if project.NotJudged {
			count++
		}
	}
	return count
}

func pluralOf(count int, noun string) string {
	if count == 1 {
		return noun
	}
	return noun + "s"
}

func anyFailed(projects []reportchecks.Project) bool {
	return slices.ContainsFunc(projects, func(project reportchecks.Project) bool { return !project.Passed })
}

func anyIncomplete(projects []reportchecks.Project) bool {
	return slices.ContainsFunc(projects, func(project reportchecks.Project) bool { return project.AnalysisIncomplete })
}

func levelOf(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case severityError:
		return levelFailure
	case severityWarning:
		return levelWarning
	default:
		return levelNotice
	}
}

func findingMessage(finding reportchecks.Finding) string {
	if evidencedto.IsBridge(finding.Provenance) {
		return finding.Message + " (" + evidencedto.BridgeLabel + ")"
	}
	return finding.Message
}

func findingTitle(finding reportchecks.Finding) string {
	switch {
	case finding.Tool != "" && finding.RuleID != "":
		return finding.Tool + " (" + finding.RuleID + ")"
	case finding.Tool != "":
		return finding.Tool
	default:
		return finding.RuleID
	}
}

const (
	maxLineBytes = 2000
	maxNameBytes = 200
)

type section struct {
	header string
	lines  []string
	more   func(count int) string
	footer string
}

func summaryOf(report reportchecks.Report, limit int) string {
	var head strings.Builder
	head.WriteString("## Gavel verdict\n\n")
	head.WriteString("| Project | Verdict | New | Fixed | Coverage |\n")
	head.WriteString("|---------|---------|-----|-------|----------|\n")
	for _, project := range report.Projects {
		fixed, fresh := noFigure, noFigure
		switch {
		case project.NotJudged:
		case project.Absolute:
		case project.Compared:
			if project.WhyFixedUnknown == "" {
				fixed = fmt.Sprintf("%d", project.Fixed)
			}
			fresh = fmt.Sprintf("%d", project.New)
		default:
			fresh = fmt.Sprintf("%d", project.New)
		}
		fmt.Fprintf(&head, "| %s | %s | %s | %s | %s |\n",
			truncated(project.Name, maxNameBytes), verdictMark(project), fresh, fixed, coverageCell(project.Coverage))
	}
	sections := []section{notesSection(report.Projects), unreadableSection(report.Unreadable), violationsSection(report.Violations)}
	return head.String() + fitted(sections, limit-head.Len())
}

func notesSection(projects []reportchecks.Project) section {
	var lines []string
	for _, project := range projects {
		for _, note := range project.Notes {
			lines = append(lines, truncated(fmt.Sprintf("- `%s`: %s", truncated(project.Name, maxNameBytes), note.Text), maxLineBytes-1)+"\n")
		}
	}
	return section{header: "\n### Notes\n\n", lines: lines, more: func(count int) string { return fmt.Sprintf("- … and %d more notes\n", count) }}
}

func unreadableSection(unreadable []string) section {
	lines := make([]string, 0, len(unreadable))
	for _, name := range unreadable {
		lines = append(lines, fmt.Sprintf("- `%s`\n", truncated(name, maxNameBytes)))
	}
	return section{
		header: "\n### Verdicts that could not be read\n\n",
		lines:  lines,
		more: func(count int) string {
			return fmt.Sprintf("- … and %d more verdicts that could not be read\n", count)
		},
		footer: "\nRun `gavel judge` again.\n",
	}
}

func violationsSection(violations []reportchecks.Violation) section {
	lines := make([]string, 0, len(violations))
	for _, violation := range violations {
		lines = append(lines, truncated(strings.TrimSuffix(violationLine(violation), "\n"), maxLineBytes-1)+"\n")
	}
	return section{header: "\n### Architecture violations\n\n", lines: lines, more: moreViolationsLine}
}

func (each section) empty() bool { return len(each.lines) == 0 }

func (each section) fixedCost() int {
	return len(each.header) + len(each.more(len(each.lines))) + len(each.footer)
}

func (each section) size() int {
	total := len(each.header) + len(each.footer)
	for _, line := range each.lines {
		total += len(line)
	}
	return total
}

func fitted(sections []section, room int) string {
	var builder strings.Builder
	for index, each := range sections {
		if each.empty() {
			continue
		}
		reserved := 0
		for _, later := range sections[index+1:] {
			if !later.empty() {
				reserved += later.fixedCost()
			}
		}
		listed := each.within(room - reserved)
		builder.WriteString(listed)
		room -= len(listed)
	}
	return builder.String()
}

func (each section) within(room int) string {
	var builder strings.Builder
	builder.WriteString(each.header)
	if each.size() <= room {
		for _, line := range each.lines {
			builder.WriteString(line)
		}
		builder.WriteString(each.footer)
		return builder.String()
	}
	used := len(each.header) + len(each.more(len(each.lines))) + len(each.footer)
	listed := 0
	for _, line := range each.lines {
		if used+len(line) > room {
			break
		}
		builder.WriteString(line)
		used += len(line)
		listed++
	}
	builder.WriteString(each.more(len(each.lines) - listed))
	builder.WriteString(each.footer)
	return builder.String()
}

func moreViolationsLine(count int) string {
	return fmt.Sprintf("- … and %d more architecture violations\n", count)
}

func violationLine(violation reportchecks.Violation) string {
	place := "`" + violation.SourcePkg + "`"
	if violation.TargetPkg != "" {
		place += " → `" + violation.TargetPkg + "`"
	}
	return fmt.Sprintf("- %s (%s): %s\n", place, violation.Rule, violation.Message)
}

func truncated(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	const mark = "…"
	cut := limit - len(mark)
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + mark
}

func verdictMark(project reportchecks.Project) string {
	if project.NotJudged {
		return "❌ not judged"
	}
	if project.Passed {
		return "✅ pass"
	}
	return "❌ fail"
}

func coverageCell(measured *float64) string {
	if measured == nil {
		return noFigure
	}
	return percent.Figure(*measured).Text()
}
