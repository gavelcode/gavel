package render_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/render"
)

func TestJudgeVerdictPass(t *testing.T) {
	got := render.JudgeVerdict("pass", "/tmp/case.json", render.Counts{}, 85.5, render.CoverageShown, 90*time.Second)
	assert.Contains(t, got, "PASS")
	assert.Contains(t, got, "85.5%")
	assert.Contains(t, got, "1m 30s")
}

func TestJudgeVerdictFailWithFindings(t *testing.T) {
	got := render.JudgeVerdict("fail", "/tmp/case.json", render.Counts{Findings: 3, NewFindings: 3}, 40.0, render.CoverageShown, 5*time.Second)
	assert.Contains(t, got, "FAIL")
	assert.Contains(t, got, "3 findings")
	assert.NotContains(t, got, "violations")
	assert.Contains(t, got, "5s")
}

func TestJudgeVerdictFailWithViolations(t *testing.T) {
	got := render.JudgeVerdict("fail", "/tmp/case.json", render.Counts{Findings: 2, NewFindings: 2, Violations: 5, NewViolations: 5}, 60.0, render.CoverageShown, 3723*time.Second)
	assert.Contains(t, got, "FAIL")
	assert.Contains(t, got, "2 findings")
	assert.Contains(t, got, "5 violations")
	assert.Contains(t, got, "1h 2m 3s")
}

func TestJudgeVerdictSaysTheTotalAndHowManyAreNewForFindingsAndViolationsAlike(t *testing.T) {
	counts := render.Counts{Findings: 11, NewFindings: 2, Violations: 3, NewViolations: 1}

	got := render.JudgeVerdict("fail", "core", counts, 60.0, render.CoverageShown, time.Second)

	assert.Contains(t, got, "11 findings (2 new)")
	assert.Contains(t, got, "3 violations (1 new)")
}

func TestJudgeVerdictNamesNoViolationsWhenThereAreNone(t *testing.T) {
	got := render.JudgeVerdict("fail", "core", render.Counts{Findings: 1, NewFindings: 1}, 60.0, render.CoverageShown, time.Second)

	assert.Contains(t, got, "1 findings (1 new)")
	assert.NotContains(t, got, "violations")
}

func TestJudgeVerdictCoverageSkipped(t *testing.T) {
	got := render.JudgeVerdict("pass", "/tmp/case.json", render.Counts{}, 0, render.CoverageOmitted, 10*time.Second)
	assert.Contains(t, got, "PASS")
	assert.NotContains(t, got, "coverage")
}

func TestFirstRunHint(t *testing.T) {
	got := render.FirstRunHint()
	assert.Contains(t, got, "first run")
	assert.Contains(t, got, "baseline saved")
	assert.Contains(t, got, "new findings only")
}

func TestRulingLinePassed(t *testing.T) {
	got := render.RulingLine("code_quality", true, "0 findings", false)
	assert.Contains(t, got, "code_quality")
	assert.Contains(t, got, "PASS")
	assert.Contains(t, got, "0 findings")
	assert.Contains(t, got, "├─")
}

func TestRulingLineFailed(t *testing.T) {
	got := render.RulingLine("coverage", false, "65.0% < 80.0%", true)
	assert.Contains(t, got, "coverage")
	assert.Contains(t, got, "FAIL")
	assert.Contains(t, got, "65.0% < 80.0%")
	assert.Contains(t, got, "└─")
}

func TestRulingLineEmptyDetail(t *testing.T) {
	got := render.RulingLine("architecture", true, "", false)
	assert.Contains(t, got, "architecture")
	assert.Contains(t, got, "PASS")
}

func TestRulingNotEvaluatedLineIsNeitherPassNorFail(t *testing.T) {
	got := render.RulingNotEvaluatedLine("coverage", false)

	assert.Contains(t, got, "coverage: ")
	assert.Contains(t, got, "NOT EVALUATED")
	assert.NotContains(t, got, "PASS")
	assert.NotContains(t, got, "FAIL")
	assert.Contains(t, got, "├─")
}

func TestSummaryTableMultipleProjects(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "core", Verdict: "fail", Findings: 792, NewFindings: 0, Coverage: 73.1, Violations: 13, NewViolations: 4},
		{Name: "cli", Verdict: "pass", Findings: 667, NewFindings: 0, Coverage: 0.0, Violations: 0},
		{Name: "server", Verdict: "pass", Findings: 794, NewFindings: 0, Coverage: 0.0, Violations: 0},
	}

	got := render.SummaryTable(projects, 90*time.Second)

	assert.Contains(t, got, "SUMMARY")
	assert.Contains(t, got, "core")
	assert.Contains(t, got, "cli")
	assert.Contains(t, got, "server")
	assert.Contains(t, got, "FAIL")
	assert.Contains(t, got, "PASS")
	assert.Contains(t, got, "73.1%")
	assert.Contains(t, got, "13 violations (4 new)")
	assert.Contains(t, got, "1/3 FAILED")
	assert.Contains(t, got, "1m 30s")
}

func TestSummaryTableAllPass(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "core", Verdict: "pass", Findings: 10, NewFindings: 0, Coverage: 95.0, Violations: 0},
		{Name: "web", Verdict: "pass", Findings: 5, NewFindings: 0, Coverage: 88.0, Violations: 0},
	}

	got := render.SummaryTable(projects, 30*time.Second)

	assert.Contains(t, got, "2/2 PASSED")
	assert.NotContains(t, got, "FAILED")
}

func TestSummaryTableLongProjectName(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "very-long-project-name", Verdict: "pass", Findings: 5, NewFindings: 0, Coverage: 90.0, Violations: 0},
		{Name: "short", Verdict: "pass", Findings: 3, NewFindings: 0, Coverage: 85.0, Violations: 0},
	}

	got := render.SummaryTable(projects, 10*time.Second)

	assert.Contains(t, got, "very-long-project-name")
	assert.Contains(t, got, "2/2 PASSED")
}

func TestSummaryTableSingleProjectReturnsEmpty(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "core", Verdict: "pass", Findings: 10, NewFindings: 0, Coverage: 95.0, Violations: 0},
	}

	got := render.SummaryTable(projects, 10*time.Second)

	assert.Empty(t, got)
}

func TestJudgedByServer(t *testing.T) {
	got := render.JudgedByServer("https://gavel.example")
	assert.Contains(t, got, "judged by the quality gate of https://gavel.example")
}

func TestJudgedWithGate(t *testing.T) {
	tests := map[string]struct {
		gateFrom  string
		serverURL string
		want      string
	}{
		"no gate at all":        {gateFrom: "none", serverURL: "https://gavel.example", want: "judged without a quality gate"},
		"no server":             {gateFrom: "gavel.yaml", want: "judged with the quality gate of gavel.yaml"},
		"gate of the server":    {gateFrom: "server", serverURL: "https://gavel.example", want: "judged with the quality gate of https://gavel.example; nothing was sent"},
		"server without a gate": {gateFrom: "gavel.yaml", serverURL: "https://gavel.example", want: "judged with the quality gate of gavel.yaml, not the server's, which has none for core; nothing was sent"},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Contains(t, render.JudgedWithGate("core", testCase.gateFrom, testCase.serverURL), testCase.want)
		})
	}
}

func TestCoverageBlockMultipleItems(t *testing.T) {
	items := []render.CoverageItem{
		{Path: "core/domain/", CoveredLines: 500, TotalLines: 500, Percent: 100.0},
		{Path: "core/infra/", CoveredLines: 80, TotalLines: 100, Percent: 80.0},
	}
	got := render.CoverageBlock(items)
	assert.Contains(t, got, "core/domain/")
	assert.Contains(t, got, "100.0%")
	assert.Contains(t, got, "core/infra/")
	assert.Contains(t, got, "80.0%")
	assert.Contains(t, got, "├─")
	assert.Contains(t, got, "└─")
}

func TestCoverageBlockEmpty(t *testing.T) {
	got := render.CoverageBlock(nil)
	assert.Empty(t, got)
}

func TestJudgeVerdictNoCoverageDataIsNotShownAsZero(t *testing.T) {
	got := render.JudgeVerdict("pass", "/tmp/case.json", render.Counts{}, 0, render.CoverageMissing, 10*time.Second)

	assert.Contains(t, got, "coverage not measured")
	assert.NotContains(t, got, "0.0%")
}

func TestSummaryTableShowsADashWhereCoverageWasNotMeasured(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "core", Verdict: "pass", Coverage: 91.5},
		{Name: "web", Verdict: "pass", CoverageDisplay: render.CoverageMissing},
		{Name: "tools", Verdict: "pass", CoverageDisplay: render.CoverageOmitted},
	}

	got := render.SummaryTable(projects, time.Second)

	assert.Contains(t, got, "91.5%")
	assert.NotContains(t, got, "0.0%")
}

func TestTheVerdictLineAndTheTableWriteTheSameFigureRoundedDown(t *testing.T) {
	line := render.JudgeVerdict("pass", "core", render.Counts{}, 66.69, render.CoverageShown, time.Second)
	table := render.SummaryTable([]render.ProjectSummary{
		{Name: "core", Verdict: "pass", Coverage: 66.69},
		{Name: "cli", Verdict: "pass", Coverage: 80},
	}, time.Second)

	assert.Contains(t, line, "66.6% coverage")
	assert.Contains(t, table, "66.6%")
	assert.NotContains(t, table, "66.7%")
}

func TestJudgeVerdictOfAnAbsoluteRunSaysNothingWasComparedInsteadOfCountingNewOnes(t *testing.T) {
	counts := render.Counts{Findings: 40, Violations: 3, NotCompared: "absolute run"}

	got := render.JudgeVerdict("fail", "core", counts, 60.0, render.CoverageShown, time.Second)

	assert.Contains(t, got, "40 findings (not compared: absolute run)")
	assert.Contains(t, got, "3 violations (not compared: absolute run)")
	assert.NotContains(t, got, "new)")
}

func TestSummaryTableOfAnAbsoluteRunSaysNothingWasCompared(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "core", Verdict: "fail", Findings: 40, Violations: 2, NotCompared: "absolute run"},
		{Name: "web", Verdict: "pass", Findings: 1, NewFindings: 1},
	}

	got := render.SummaryTable(projects, time.Second)

	assert.Contains(t, got, "40 (not compared: absolute run)")
	assert.Contains(t, got, "2 violations (not compared: absolute run)")
	assert.Contains(t, got, "1 (1 new)")
}

func TestANoteIsOneLineMarkedAsAWarning(t *testing.T) {
	got := render.Note("No baseline to compare with: every finding counts as new.")

	assert.Equal(t, "  ⚠ No baseline to compare with: every finding counts as new.\n", got)
}

func TestSummaryTableAProjectThatWasNotJudgedHasNoFiguresAndSaysSo(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "core", Verdict: "pass", Findings: 10, Coverage: 95.0, CoverageDisplay: render.CoverageShown},
		{Name: "ghost", Verdict: "fail", NotJudged: true},
	}

	got := render.SummaryTable(projects, 10*time.Second)

	var row string
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "ghost") {
			row = line
		}
	}
	assert.Contains(t, row, "not judged")
	assert.NotContains(t, row, "FAIL")
	assert.NotContains(t, row, "0 (0 new)")
	assert.NotContains(t, row, "%")
	assert.Contains(t, got, "1/2 FAILED")
}

func TestSummaryTableADashIsAnArchitectureThatWasNotMeasuredAndZeroIsOneMeasuredClean(t *testing.T) {
	projects := []render.ProjectSummary{
		{Name: "measured", Verdict: "pass", Coverage: 90.0, ArchitectureMeasured: true, CoverageDisplay: render.CoverageShown},
		{Name: "missing", Verdict: "pass", Coverage: 90.0, CoverageDisplay: render.CoverageShown},
	}

	got := render.SummaryTable(projects, time.Second)

	rows := map[string]string{}
	for _, line := range strings.Split(got, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && (fields[0] == "measured" || fields[0] == "missing") {
			rows[fields[0]] = fields[len(fields)-1]
		}
	}
	assert.Equal(t, "0", rows["measured"])
	assert.Equal(t, "—", rows["missing"])
}
