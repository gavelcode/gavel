package checks

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/render"
)

const (
	defaultCheckName = "gavel"
	severityError    = "error"
	severityWarning  = "warning"
	statusExisting   = "existing"
	provenanceBridge = "bridge"
	minGitHubLine    = 1
)

type Options struct {
	CheckName string
	HeadSHA   string
	NewOnly   bool

	Unreadable []string
}

func Build(verdicts []outputjson.Verdict, opts Options) reportchecks.CheckRun {
	return reportchecks.CheckRun{
		Name:        checkName(opts.CheckName),
		HeadSHA:     headSHA(opts.HeadSHA, verdicts),
		Conclusion:  conclusion(verdicts, opts.Unreadable),
		Title:       title(conclusion(verdicts, opts.Unreadable)),
		Summary:     summary(verdicts, opts.Unreadable),
		Annotations: annotations(verdicts, opts.NewOnly),
	}
}

func checkName(name string) string {
	if name == "" {
		return defaultCheckName
	}
	return name
}

func headSHA(override string, verdicts []outputjson.Verdict) string {
	if override != "" {
		return override
	}
	if len(verdicts) > 0 {
		return verdicts[0].CommitSHA
	}
	return ""
}

func conclusion(verdicts []outputjson.Verdict, unreadable []string) string {
	if len(unreadable) > 0 {
		return reportchecks.ConclusionFailure
	}
	for _, verdict := range verdicts {
		if !finalize.Approves(verdict.Verdict) {
			return reportchecks.ConclusionFailure
		}
	}
	return reportchecks.ConclusionSuccess
}

func title(conclusion string) string {
	if conclusion == reportchecks.ConclusionFailure {
		return "Gavel: quality gate failed"
	}
	return "Gavel: quality gate passed"
}

func annotations(verdicts []outputjson.Verdict, newOnly bool) []reportchecks.Annotation {
	var out []reportchecks.Annotation
	for _, verdict := range verdicts {
		for _, finding := range verdict.Findings {
			if newOnly && finding.Status == statusExisting {
				continue
			}
			out = append(out, reportchecks.Annotation{
				Path:      finding.FilePath,
				StartLine: clampLine(finding.Line),
				EndLine:   clampLine(finding.Line),
				Level:     level(finding.Severity),
				Title:     findingTitle(finding),
				Message:   findingMessage(finding),
			})
		}
	}
	return out
}

func findingMessage(finding outputjson.VerdictFinding) string {
	if finding.Provenance == provenanceBridge {
		return finding.Message + " (" + render.BridgeLabel + ")"
	}
	return finding.Message
}

func clampLine(line int) int {
	return max(line, minGitHubLine)
}

func level(severity string) reportchecks.Level {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case severityError:
		return reportchecks.LevelFailure
	case severityWarning:
		return reportchecks.LevelWarning
	default:
		return reportchecks.LevelNotice
	}
}

func findingTitle(finding outputjson.VerdictFinding) string {
	switch {
	case finding.Tool != "" && finding.RuleID != "":
		return finding.Tool + " (" + finding.RuleID + ")"
	case finding.Tool != "":
		return finding.Tool
	default:
		return finding.RuleID
	}
}

func summary(verdicts []outputjson.Verdict, unreadable []string) string {
	var builder strings.Builder
	builder.WriteString("## Gavel verdict\n\n")
	builder.WriteString("| Project | Verdict | New | Fixed | Coverage |\n")
	builder.WriteString("|---------|---------|-----|-------|----------|\n")
	for _, verdict := range verdicts {
		newCount, fixedCount := 0, 0
		if verdict.Delta != nil {
			newCount = verdict.Delta.NewCount
			fixedCount = verdict.Delta.FixedCount
		}
		fmt.Fprintf(&builder, "| %s | %s | %d | %d | %s |\n",
			verdict.Name, verdictMark(verdict.Verdict), newCount, fixedCount, coverageCell(verdict.CoveragePercent))
	}
	writeViolations(&builder, verdicts)
	writeUnreadable(&builder, unreadable)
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

func verdictMark(verdict string) string {
	if finalize.Approves(verdict) {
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

func writeViolations(builder *strings.Builder, verdicts []outputjson.Verdict) {
	var violations []outputjson.VerdictViolation
	for _, verdict := range verdicts {
		violations = append(violations, verdict.Violations...)
	}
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
