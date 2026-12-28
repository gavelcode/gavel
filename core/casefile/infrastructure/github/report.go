package github

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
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
			Title:           findingTitle(finding),
			Message:         findingMessage(finding),
		})
	}
	return checkRun{
		name:        report.Name,
		headSHA:     report.HeadSHA,
		conclusion:  report.Conclusion,
		title:       titleOf(report.Conclusion),
		summary:     summaryOf(report),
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

func summaryOf(report reportchecks.Report) string {
	var builder strings.Builder
	builder.WriteString("## Gavel verdict\n\n")
	builder.WriteString("| Project | Verdict | New | Fixed | Coverage |\n")
	builder.WriteString("|---------|---------|-----|-------|----------|\n")
	for _, project := range report.Projects {
		fmt.Fprintf(&builder, "| %s | %s | %d | %d | %s |\n",
			project.Name, verdictMark(project.Passed), project.New, project.Fixed, coverageCell(project.Coverage))
	}
	writeViolations(&builder, report.Violations)
	writeUnreadable(&builder, report.Unreadable)
	return builder.String()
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

func coverageCell(percent *float64) string {
	if percent == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *percent)
}

func writeViolations(builder *strings.Builder, violations []reportchecks.Violation) {
	if len(violations) == 0 {
		return
	}
	builder.WriteString("\n### Architecture violations\n\n")
	for _, violation := range violations {
		place := "`" + violation.SourcePkg + "`"
		if violation.TargetPkg != "" {
			place += " → `" + violation.TargetPkg + "`"
		}
		fmt.Fprintf(builder, "- %s (%s): %s\n", place, violation.Rule, violation.Message)
	}
}
