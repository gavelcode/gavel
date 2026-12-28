package github

import (
	"fmt"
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
		title:       titleOf(report.Conclusion),
		summary:     summaryOf(report, maxSummaryBytes),
		annotations: annotations,
	}
}

func titleOf(conclusion string) string {
	if conclusion == reportchecks.ConclusionFailure {
		return "Gavel: quality gate failed"
	}
	return "Gavel: quality gate passed"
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
	var uncompared []string
	for _, project := range report.Projects {
		fixed := "—"
		if project.Compared {
			fixed = fmt.Sprintf("%d", project.Fixed)
		} else {
			uncompared = append(uncompared, project.Name)
		}
		fmt.Fprintf(&head, "| %s | %s | %d | %s | %s |\n",
			project.Name, verdictMark(project.Passed), project.New, fixed, coverageCell(project.Coverage))
	}
	if len(uncompared) > 0 {
		fmt.Fprintf(&head, "\nNo baseline to compare with for %s: every finding counts as new.\n", strings.Join(uncompared, ", "))
	}
	var tail strings.Builder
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
		return "—"
	}
	return percent.Figure(*measured).Text()
}
