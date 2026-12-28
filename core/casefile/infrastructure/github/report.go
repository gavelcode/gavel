package github

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/platform/domain/percent"
)

const (
	levelFailure = "failure"
	levelWarning = "warning"
	levelNotice  = "notice"

	severityError    = "error"
	severityWarning  = "warning"
	provenanceBridge = "bridge"
	bridgeLabel      = "bridge — not guaranteed by gavel"
	noFigure         = "—"
	minGitHubLine    = 1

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

func anyFailed(projects []reportchecks.Project) bool {
	return slices.ContainsFunc(projects, func(project reportchecks.Project) bool { return !project.Passed })
}

func anyIncomplete(projects []reportchecks.Project) bool {
	return slices.ContainsFunc(projects, func(project reportchecks.Project) bool { return len(project.Incomplete) > 0 })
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
	if finding.Provenance == provenanceBridge {
		return finding.Message + " (" + bridgeLabel + ")"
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

func summaryOf(report reportchecks.Report, limit int) string {
	var head strings.Builder
	head.WriteString("## Gavel verdict\n\n")
	head.WriteString("| Project | Verdict | New | Fixed | Coverage |\n")
	head.WriteString("|---------|---------|-----|-------|----------|\n")
	var uncompared, absolute []string
	for _, project := range report.Projects {
		fixed, fresh := noFigure, noFigure
		switch {
		case project.Absolute:
			absolute = append(absolute, project.Name)
		case project.Compared:
			fixed = fmt.Sprintf("%d", project.Fixed)
			fresh = fmt.Sprintf("%d", project.New)
		default:
			uncompared = append(uncompared, project.Name)
			fresh = fmt.Sprintf("%d", project.New)
		}
		fmt.Fprintf(&head, "| %s | %s | %s | %s | %s |\n",
			project.Name, verdictMark(project.Passed), fresh, fixed, coverageCell(project.Coverage))
	}
	if len(uncompared) > 0 {
		fmt.Fprintf(&head, "\nNo baseline to compare with for %s: every finding counts as new.\n", strings.Join(uncompared, ", "))
	}
	if len(absolute) > 0 {
		fmt.Fprintf(&head, "\nNot compared for %s: absolute run, so no finding counts as new.\n", strings.Join(absolute, ", "))
	}
	var tail strings.Builder
	writeIncomplete(&tail, report.Projects)
	writeUnreadable(&tail, report.Unreadable)
	room := limit - head.Len() - tail.Len()
	return head.String() + violationsWithin(report.Violations, room) + tail.String()
}

func violationsWithin(violations []reportchecks.Violation, room int) string {
	if len(violations) == 0 {
		return ""
	}
	const header = "\n### Architecture violations\n\n"
	lines := make([]string, 0, len(violations))
	total := len(header)
	for _, violation := range violations {
		line := violationLine(violation)
		lines = append(lines, line)
		total += len(line)
	}
	var builder strings.Builder
	builder.WriteString(header)
	if total <= room {
		for _, line := range lines {
			builder.WriteString(line)
		}
		return builder.String()
	}
	reserved := len(moreViolationsLine(len(lines)))
	used := len(header) + reserved
	listed := 0
	for _, line := range lines {
		if used+len(line) > room {
			break
		}
		builder.WriteString(line)
		used += len(line)
		listed++
	}
	builder.WriteString(moreViolationsLine(len(lines) - listed))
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

func writeIncomplete(builder *strings.Builder, projects []reportchecks.Project) {
	if !anyIncomplete(projects) {
		return
	}
	builder.WriteString("\n### Analysis incomplete\n\nThe verdict comes from an analysis that did not run in full: an absence of findings does not mean the code is clean.\n\n")
	for _, project := range projects {
		for _, failed := range project.Incomplete {
			label := ""
			if failed.Degraded {
				label = " (incomplete)"
			}
			fmt.Fprintf(builder, "- `%s`: `%s`%s — %s\n", project.Name, failed.Tool, label, failed.Reason)
		}
	}
}

func writeUnreadable(builder *strings.Builder, unreadable []string) {
	if len(unreadable) == 0 {
		return
	}
	builder.WriteString("\n### Verdicts that could not be read\n\n")
	for _, name := range unreadable {
		fmt.Fprintf(builder, "- `%s`\n", name)
	}
	builder.WriteString("\nRun `gavel judge` again.\n")
}

func verdictMark(passed bool) string {
	if passed {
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
