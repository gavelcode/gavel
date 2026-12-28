package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/platform/application/figures"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

type CoverageDisplay int

const (
	CoverageShown CoverageDisplay = iota
	CoverageOmitted
	CoverageMissing
)

type Counts struct {
	Findings      int
	NewFindings   int
	Violations    int
	NewViolations int
	NotCompared   string
}

func (counts Counts) findingsText() string {
	if counts.NotCompared != "" {
		return fmt.Sprintf("%d findings (not compared: %s)", counts.Findings, counts.NotCompared)
	}
	return fmt.Sprintf("%d findings (%d new)", counts.Findings, counts.NewFindings)
}

func (counts Counts) violationsText() string {
	if counts.NotCompared != "" {
		return fmt.Sprintf("%d violations (not compared: %s)", counts.Violations, counts.NotCompared)
	}
	return fmt.Sprintf("%d violations (%d new)", counts.Violations, counts.NewViolations)
}

func JudgeVerdict(verdict, caseFilePath string, counts Counts, coveragePercent float64, coverage CoverageDisplay, elapsed time.Duration) string {
	coverageInfo := ""
	switch coverage {
	case CoverageShown:
		coverageInfo = " | " + figures.Figure(coveragePercent).Text() + " coverage"
	case CoverageMissing:
		coverageInfo = " | coverage not measured"
	case CoverageOmitted:
	}
	elapsedInfo := ui.Dim.Render(fmt.Sprintf("  (%s)", ui.Elapsed(elapsed)))
	if finalize.Approves(verdict) {
		return "\n" + ui.Success.Render("\u2696  VERDICT: PASS") + ui.Dim.Render(coverageInfo+" \u2014 "+caseFilePath) + elapsedInfo + "\n"
	}
	detail := counts.findingsText()
	if counts.Violations > 0 {
		detail += ", " + counts.violationsText()
	}
	return "\n" + ui.Error.Render(fmt.Sprintf("\u2696  VERDICT: FAIL \u2014 %s", detail)) + ui.Dim.Render(coverageInfo+" \u2014 "+caseFilePath) + elapsedInfo + "\n"
}

func RulingLine(subtype string, passed bool, detail string, last bool) string {
	status := ui.Success.Render("PASS")
	if !passed {
		status = ui.Error.Render("FAIL")
	}
	prefix := ui.Branch(last)
	info := fmt.Sprintf("%s: %s", subtype, status)
	if detail != "" {
		info += ui.Dim.Render(fmt.Sprintf(" — %s", detail))
	}
	return fmt.Sprintf("  %s %s\n", prefix, info)
}

func RulingNotEvaluatedLine(subtype string, last bool) string {
	prefix := ui.Branch(last)
	return fmt.Sprintf("  %s %s: %s\n", prefix, subtype, ui.Dim.Render("NOT EVALUATED"))
}

func FirstRunHint() string {
	return fmt.Sprintf("  %s\n", ui.Dim.Render("first run — baseline saved. Future runs will evaluate new findings only."))
}

func JudgedByServer(serverURL string) string {
	return fmt.Sprintf("  %s\n", ui.Dim.Render("judged by the quality gate of "+serverURL))
}

func JudgedWithGate(project, gateFrom, serverURL string) string {
	switch {
	case serverURL == "":
		return fmt.Sprintf("  %s\n", ui.Dim.Render("judged with the quality gate of gavel.yaml"))
	case gateFrom == "server":
		return fmt.Sprintf("  %s\n", ui.Dim.Render("judged with the quality gate of "+serverURL+"; nothing was sent"))
	}
	return fmt.Sprintf("  %s\n", ui.Dim.Render("judged with the quality gate of gavel.yaml, not the server's, which has none for "+project+"; nothing was sent"))
}

func GateAdopted(project string) string {
	return fmt.Sprintf("  %s\n", ui.Dim.Render(GateAdoptedText(project)))
}

func GateAdoptedText(project string) string {
	return "the server had no quality gate for " + project + ": it now uses the one in gavel.yaml"
}

func BuildWarning() string {
	return ui.GoldBar.Render("  ⚠ bazel build had failures — results may be incomplete; verdict is unreliable") + "\n"
}

func CoverageWarning(message string) string {
	return ui.GoldBar.Render("  ⚠ "+message) + "\n"
}

func NoAnalyzerLooked(project, file string) string {
	msg := fmt.Sprintf("  ⚠ no analyzer looked for findings in %s: 0 findings does not mean that the code is clean", project)
	if file != "" {
		msg = fmt.Sprintf("  ⚠ no analyzer of %s looks at %s: no finding is not a clean file", project, file)
	}
	return ui.GoldBar.Render(msg) + "\n"
}

func MissingTargetsWarning(project string, tools []string) string {
	msg := fmt.Sprintf("  ⚠ project %s enables %s, but no analyzable targets were found — those tools produced zero findings and are not covered by this verdict",
		project, strings.Join(tools, ", "))
	return ui.GoldBar.Render(msg) + "\n"
}

type ProjectSummary struct {
	Name        string
	Verdict     string
	Findings    int
	NewFindings int
	Coverage    float64
	Violations  int

	NewViolations   int
	NotCompared     string
	CoverageDisplay CoverageDisplay
}

func SummaryTable(projects []ProjectSummary, elapsed time.Duration) string {
	if len(projects) <= 1 {
		return ""
	}

	nameW := len("PROJECT")
	for _, proj := range projects {
		if len(proj.Name) > nameW {
			nameW = len(proj.Name)
		}
	}

	header := fmt.Sprintf("\n%s\n\n  %-*s  %-7s  %10s  %10s  %s\n",
		ui.Title.Render("⚖  SUMMARY"),
		nameW, "PROJECT", "VERDICT", "FINDINGS", "COVERAGE", "ARCHITECTURE")

	var rows string
	failed := 0
	for _, proj := range projects {
		verdict := ui.Success.Render("PASS")
		if !finalize.Approves(proj.Verdict) {
			verdict = ui.Error.Render("FAIL")
			failed++
		}
		findingsCol := fmt.Sprintf("%d (%d new)", proj.Findings, proj.NewFindings)
		if proj.NotCompared != "" {
			findingsCol = fmt.Sprintf("%d (not compared: %s)", proj.Findings, proj.NotCompared)
		}
		coverageCol := "—"
		if proj.CoverageDisplay == CoverageShown {
			coverageCol = figures.Figure(proj.Coverage).Text()
		}
		archCol := "—"
		if proj.Violations > 0 {
			archCol = Counts{Violations: proj.Violations, NewViolations: proj.NewViolations, NotCompared: proj.NotCompared}.violationsText()
		}
		rows += fmt.Sprintf("  %-*s  %s   %10s  %10s  %s\n",
			nameW, proj.Name, verdict, findingsCol, coverageCol, archCol)
	}

	status := ui.Success.Render(fmt.Sprintf("  %d/%d PASSED", len(projects)-failed, len(projects)))
	if failed > 0 {
		status = ui.Error.Render(fmt.Sprintf("  %d/%d FAILED", failed, len(projects)))
	}
	footer := "\n" + status + ui.Dim.Render(fmt.Sprintf("  (%s)", ui.Elapsed(elapsed))) + "\n"

	return header + rows + footer
}

type CoverageItem struct {
	Path         string
	CoveredLines int
	TotalLines   int
	Percent      float64
}

func CoverageBlock(items []CoverageItem) string {
	if len(items) == 0 {
		return ""
	}
	var out string
	out += ui.Dim.Render("  Coverage by directory:") + "\n"
	for i, item := range items {
		prefix := ui.BranchMiddle
		if i == len(items)-1 {
			prefix = ui.BranchLast
		}
		pct := figures.Figure(item.Percent).Text()
		detail := ui.Dim.Render(fmt.Sprintf(" (%d/%d)", item.CoveredLines, item.TotalLines))
		out += fmt.Sprintf("  %s %s %s%s\n", prefix, item.Path, pct, detail)
	}
	return out
}
