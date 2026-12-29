package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func fakeCLI(t *testing.T, jsonOutput string) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "fake-gavel")
	content := "#!/bin/sh\ncat <<'ENDJSON'\n" + jsonOutput + "\nENDJSON\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}

func fakeCLIWithExitCode(t *testing.T, jsonOutput string, exitCode int) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "fake-gavel")
	content := "#!/bin/sh\ncat <<'ENDJSON'\n" + jsonOutput + "\nENDJSON\nexit " + fmt.Sprintf("%d", exitCode) + "\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}

func TestRunJudge_PassingProject(t *testing.T) {
	judgeJSON := `{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"coverage_percent":85.3,"rulings":[{"subtype":"findings","passed":true,"detail":"0 findings"}]}]}`
	cli := fakeCLI(t, judgeJSON)

	result, err := runJudge(context.Background(), cli, JudgeInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "core — PASS")
	assert.Contains(t, result, "Coverage: 85.3%")
}

func TestRunJudge_WithProjectFilter(t *testing.T) {
	judgeJSON := `{"projects":[{"name":"cli","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[]}]}`
	cli := fakeCLI(t, judgeJSON)

	result, err := runJudge(context.Background(), cli, JudgeInput{Project: "cli"})

	require.NoError(t, err)
	assert.Contains(t, result, "cli — PASS")
}

func TestRunJudge_FailingVerdict(t *testing.T) {
	judgeJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":5,"violations_count":0,"rulings":[{"subtype":"findings","passed":false,"detail":"5 > 0"}]}]}`
	cli := fakeCLIWithExitCode(t, judgeJSON, 1)

	result, err := runJudge(context.Background(), cli, JudgeInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "FAIL")
	assert.Contains(t, result, "Quality gate FAILED")
}

func TestRunCoverage_ShowsPercentage(t *testing.T) {
	coverageJSON := `{"projects":[{"name":"core","verdict":"pass","coverage_percent":91.5,"rulings":[{"subtype":"coverage","passed":true,"detail":"91.5% coverage (min 90.0%)"}],"coverage_by_file":[{"file_path":"main.go","covered_lines":10,"total_lines":11,"percent":90.9}]}]}`
	cli := fakeCLI(t, coverageJSON)

	result, err := runCoverage(context.Background(), cli, CoverageInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "91.5%")
	assert.Contains(t, result, "main.go")
}

func TestRunCoverage_WithFileFilter(t *testing.T) {
	coverageJSON := `{"projects":[{"name":"core","verdict":"pass","coverage_percent":80.0,"rulings":[],"coverage_by_file":[{"file_path":"a.go","covered_lines":5,"total_lines":10,"percent":50.0,"covered":[1,2,3,4,5],"uncovered":[6,7,8,9,10]},{"file_path":"b.go","covered_lines":10,"total_lines":10,"percent":100.0}]}]}`
	cli := fakeCLI(t, coverageJSON)

	result, err := runCoverage(context.Background(), cli, CoverageInput{Files: []string{"a.go"}})

	require.NoError(t, err)
	assert.Contains(t, result, "a.go")
	assert.Contains(t, result, "uncovered:")
	assert.NotContains(t, result, "b.go")
}

func TestRunCoverage_WithProjectFilter(t *testing.T) {
	coverageJSON := `{"projects":[{"name":"web","verdict":"pass","coverage_percent":60.0,"rulings":[]}]}`
	cli := fakeCLI(t, coverageJSON)

	result, err := runCoverage(context.Background(), cli, CoverageInput{Project: "web"})

	require.NoError(t, err)
	assert.Contains(t, result, "web")
	assert.Contains(t, result, "60.0%")
}

func TestRunLintFile_WithFindings(t *testing.T) {
	lintJSON := `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"main.go","line":10,"message":"unused var","fingerprint":"fp1"},{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"other.go","line":5,"message":"unchecked","fingerprint":"fp2"}]}]}`
	cli := fakeCLI(t, lintJSON)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "main.go")
	assert.Contains(t, result, "unused var")
	assert.NotContains(t, result, "unchecked")
	assert.Contains(t, result, "1 new finding in other files of the same target: other.go")
}

func TestRunLintFile_NoFindings(t *testing.T) {
	lintJSON := `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"other.go","line":5,"message":"unchecked","fingerprint":"fp2"}]}]}`
	cli := fakeCLI(t, lintJSON)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "clean.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No findings in clean.go")
}

func TestRunLintFile_NewFindingsAreListed(t *testing.T) {
	lintJSON := `{"projects":[{"name":"core","delta":{"has_previous":true},"findings":[{"tool":"golangci-lint","rule_id":"govet","severity":"warning","file_path":"main.go","line":20,"message":"shadow","fingerprint":"fp3","status":"new"}]}]}`
	cli := fakeCLI(t, lintJSON)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "Line 20: [warning] shadow")
}

func TestRunTrends_WithData(t *testing.T) {
	trendsJSON := `{"runs":[{"commit_sha":"abc1234567","branch":"main","coverage_percent":92.0,"total_findings":10,"new_findings":0,"resolved_findings":2,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-14T10:00:00Z"}]}`
	cli := fakeCLI(t, trendsJSON)

	result, err := runTrends(context.Background(), cli, TrendsInput{Project: "core"})

	require.NoError(t, err)
	assert.Contains(t, result, "core")
	assert.Contains(t, result, "abc1234")
	assert.Contains(t, result, "92.0%")
}

func TestRunTrends_EmptyHistory(t *testing.T) {
	cli := fakeCLI(t, `{"runs":[]}`)

	result, err := runTrends(context.Background(), cli, TrendsInput{Project: "core"})

	require.NoError(t, err)
	assert.Contains(t, result, "No analysis history")
}

func TestRunTrends_WithBranchFilter(t *testing.T) {
	trendsJSON := `{"runs":[{"commit_sha":"abc","branch":"feat","total_findings":5,"new_findings":1,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-14T10:00:00Z"}]}`
	cli := fakeCLI(t, trendsJSON)

	result, err := runTrends(context.Background(), cli, TrendsInput{Project: "core", Branch: "feat"})

	require.NoError(t, err)
	assert.Contains(t, result, "core")
}

func TestRunTrends_AnOmittedLimitIsTenAndANegativeOneReachesTheCLIToBeRefused(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"runs":[]}`)

	_, err := runTrends(context.Background(), cli, TrendsInput{Project: "core"})
	require.NoError(t, err)
	assert.Contains(t, args(), "--limit=10")

	_, err = runTrends(context.Background(), cli, TrendsInput{Project: "core", Limit: -2})
	require.NoError(t, err)
	assert.Contains(t, args(), "--limit=-2")
}

func TestTrendTimeAgo_JustNow(t *testing.T) {
	now := time.Now().Format(time.RFC3339)
	result := trendTimeAgo(now)
	assert.Contains(t, result, "just now")
}

func TestTrendTimeAgo_HoursAgo(t *testing.T) {
	twoHoursAgo := time.Now().Add(-2 * time.Hour).Format(time.RFC3339)
	result := trendTimeAgo(twoHoursAgo)
	assert.Contains(t, result, "2h ago")
}

func TestTrendTimeAgo_DaysAgo(t *testing.T) {
	threeDaysAgo := time.Now().Add(-72 * time.Hour).Format(time.RFC3339)
	result := trendTimeAgo(threeDaysAgo)
	assert.Contains(t, result, "3d ago")
}

func TestTrendTimeAgo_InvalidFormat(t *testing.T) {
	result := trendTimeAgo("not-a-date")
	assert.Equal(t, "not-a-date", result)
}

func TestCompressRanges_Empty(t *testing.T) {
	assert.Equal(t, "", compressRanges(nil))
}

func TestCompressRanges_SingleLine(t *testing.T) {
	assert.Equal(t, "5", compressRanges([]int{5}))
}

func TestCompressRanges_ConsecutiveRange(t *testing.T) {
	assert.Equal(t, "1-5", compressRanges([]int{1, 2, 3, 4, 5}))
}

func TestCompressRanges_MixedRangesAndSingles(t *testing.T) {
	assert.Equal(t, "1-3, 7, 10-12", compressRanges([]int{1, 2, 3, 7, 10, 11, 12}))
}

func TestFormatTrendsOutput_WithMultipleEntries(t *testing.T) {
	cov1 := 95.0
	cov2 := 90.0
	data := fmt.Sprintf(`{"runs":[
		{"commit_sha":"aaabbb1234567","branch":"main","coverage_percent":%f,"total_findings":3,"new_findings":0,"resolved_findings":1,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-15T10:00:00Z"},
		{"commit_sha":"cccdddd1234567","branch":"main","coverage_percent":%f,"total_findings":5,"new_findings":2,"resolved_findings":0,"verdict_outcome":"fail","created_at":"2026-06-14T08:00:00Z"}
	],"summary":{"runs":2,"passed":1,"coverage":{"latest":%f,"change":5,"direction":"improving"},"findings":{"latest":3,"change":-2,"direction":"improving"}}}`, cov1, cov2, cov1)

	result, err := formatTrendsOutput([]byte(data), "core", trendScope{})

	require.NoError(t, err)
	assert.Contains(t, result, "Trends — core")
	assert.Contains(t, result, "aaabbb1")
	assert.Contains(t, result, "cccdddd")
	assert.Contains(t, result, "Coverage:")
	assert.Contains(t, result, "Findings:")
	assert.Contains(t, result, "Pass rate: 1/2")
}

func failingCLI(t *testing.T) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "failing-gavel")
	content := "#!/bin/sh\necho 'command failed' >&2\nexit 1\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}

func TestRunJudge_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runJudge(context.Background(), cli, JudgeInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "execute gavel judge")
}

func TestRunCoverage_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runCoverage(context.Background(), cli, CoverageInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "execute gavel judge")
}

func TestRunCoverage_ParseError(t *testing.T) {
	cli := fakeCLI(t, "not json")
	_, err := runCoverage(context.Background(), cli, CoverageInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not json")
	assert.NotContains(t, err.Error(), "invalid character")
}

func TestRunCoverage_NoCoveragePercent(t *testing.T) {
	coverageJSON := `{"projects":[{"name":"core","verdict":"pass","rulings":[]}]}`
	cli := fakeCLI(t, coverageJSON)

	result, err := runCoverage(context.Background(), cli, CoverageInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Coverage: not measured")
	assert.NotContains(t, result, "run gavel judge")
}

func TestRunLintFile_WithProjectFilter(t *testing.T) {
	lintJSON := `{"projects":[{"name":"web","findings":[{"tool":"eslint","rule_id":"no-unused-vars","severity":"warning","file_path":"app.ts","line":5,"message":"unused","fingerprint":"fp1"}]}]}`
	cli := fakeCLI(t, lintJSON)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "app.ts", Project: "web"})

	require.NoError(t, err)
	assert.Contains(t, result, "app.ts")
}

func TestRunLintFile_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "execute gavel lint")
}

func TestRunLintFile_ParseError(t *testing.T) {
	cli := fakeCLI(t, "not json")
	_, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not json")
	assert.NotContains(t, err.Error(), "invalid character")
}

func TestRunTrends_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runTrends(context.Background(), cli, TrendsInput{Project: "core"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "execute gavel trends")
}

func TestTrendTimeAgo_MinutesAgo(t *testing.T) {
	thirtyMinAgo := time.Now().Add(-30 * time.Minute).Format(time.RFC3339)
	result := trendTimeAgo(thirtyMinAgo)
	assert.Contains(t, result, "m ago")
}

func TestRunJudge_ShowsViolationDetails(t *testing.T) {
	judgeJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":2,"newness":{"new_violations":2},"rulings":[{"subtype":"architecture","passed":false,"detail":"2 violations"}],"violations":[{"rule":"no_infra_in_domain","source_pkg":"domain/foo","target_pkg":"infra/bar","message":"forbidden import"},{"rule":"no_ui_in_app","source_pkg":"application/baz","target_pkg":"userinterface/qux","message":"layer violation"}]}]}`
	cli := fakeCLIWithExitCode(t, judgeJSON, 1)

	result, err := runJudge(context.Background(), cli, JudgeInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "no_infra_in_domain: domain/foo → infra/bar")
	assert.Contains(t, result, "no_ui_in_app: application/baz → userinterface/qux")
	assert.Contains(t, result, "forbidden import")
}

func TestRunJudge_ShowsNewViolationMarker(t *testing.T) {
	judgeJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":1,"newness":{"new_violations":1},"rulings":[{"subtype":"architecture","passed":false,"detail":"1 violation"}],"violations":[{"rule":"no_infra_in_domain","source_pkg":"domain/x","target_pkg":"infra/y","message":"bad import","status":"new"}]}]}`
	cli := fakeCLIWithExitCode(t, judgeJSON, 1)

	result, err := runJudge(context.Background(), cli, JudgeInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "New architecture violations (1)")
	assert.Contains(t, result, "no_infra_in_domain: domain/x → infra/y")
}

func TestRunArch_NoViolations(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":true,"detail":"0 violations"}]}]}`
	cli := fakeCLI(t, archJSON)

	result, err := runArch(context.Background(), cli, ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No architecture violations found")
}

func TestRunArch_WithViolations(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":2,"newness":{"new_violations":2},"notes":[{"code":"no_architecture_baseline","text":"No baseline of the architecture to compare with: every violation counts as new."}],"rulings":[{"subtype":"architecture","passed":false,"detail":"2 violations"}],"violations":[{"rule":"no_infra_in_domain","source_pkg":"domain/foo","target_pkg":"infra/bar","message":"forbidden import"},{"rule":"no_ui_in_app","source_pkg":"application/baz","target_pkg":"userinterface/qux","message":"layer violation","status":"new"}]}]}`
	cli := fakeCLIWithExitCode(t, archJSON, 1)

	result, err := runArch(context.Background(), cli, ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "core")
	assert.Contains(t, result, "no_infra_in_domain: domain/foo → infra/bar")
	assert.Contains(t, result, "no_ui_in_app: application/baz → userinterface/qux")
	assert.Contains(t, result, "No baseline of the architecture to compare with: every violation counts as new.")
	assert.Contains(t, result, "forbidden import")
	assert.Contains(t, result, "layer violation")
}

func TestRunArch_WithProjectFilter(t *testing.T) {
	archJSON := `{"projects":[{"name":"server","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":true,"evaluated":true,"detail":"0 violations"}]}]}`
	cli := fakeCLI(t, archJSON)

	result, err := runArch(context.Background(), cli, ArchInput{Project: "server"})

	require.NoError(t, err)
	assert.Contains(t, result, "No architecture violations found")
}

func TestRunArch_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runArch(context.Background(), cli, ArchInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "execute gavel lint")
}

func TestFormatTrendsOutput_NoCoverage(t *testing.T) {
	data := `{"runs":[{"commit_sha":"abc","branch":"main","total_findings":0,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-15T10:00:00Z"}],"summary":{"runs":1,"passed":1,"findings":{"latest":0,"change":0,"direction":"steady"}}}`

	result, err := formatTrendsOutput([]byte(data), "core", trendScope{})

	require.NoError(t, err)
	assert.NotContains(t, result, "Coverage:")
	assert.Contains(t, result, "Findings:")
}

func fakeCLICapturingArgs(t *testing.T, jsonOutput string) (*executor.CLI, func() string) {
	t.Helper()
	tmpDir := t.TempDir()
	argsFile := filepath.Join(tmpDir, "args")
	script := filepath.Join(tmpDir, "fake-gavel")
	content := "#!/bin/sh\necho \"$@\" > " + argsFile + "\ncat <<'ENDJSON'\n" + jsonOutput + "\nENDJSON\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	read := func() string {
		b, _ := os.ReadFile(argsFile)
		return string(b)
	}
	return executor.NewWithBinary(script, tmpDir), read
}

func TestRunFindings_PassesNoBaselineUpdate(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[]}`)
	_, err := runFindings(context.Background(), cli, FindingsInput{})
	require.NoError(t, err)
	assert.Contains(t, args(), "--no-baseline-update")
}

func TestRunFindings_InvokesTheLintVerb(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[]}`)
	_, err := runFindings(context.Background(), cli, FindingsInput{Project: "core"})
	require.NoError(t, err)
	assert.Equal(t, "lint --no-baseline-update --project core --json", strings.TrimSpace(args()))
}

func TestFindingsInput_HasNoAffectedField(t *testing.T) {
	_, found := reflect.TypeOf(FindingsInput{}).FieldByName("Affected")

	assert.False(t, found)
}

func TestRunLintFile_InvokesTheLintVerb(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[]}`)
	_, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go", Project: "core"})
	require.NoError(t, err)
	assert.Equal(t, "lint --no-baseline-update --target-file main.go --project core --json", strings.TrimSpace(args()))
}

func TestRunLintFile_PassesNoBaselineUpdate(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[]}`)
	_, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})
	require.NoError(t, err)
	assert.Contains(t, args(), "--no-baseline-update")
}

func TestRunCoverage_IsADryRunThatLeavesNothingBehind(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[]}`)
	_, err := runCoverage(context.Background(), cli, CoverageInput{})
	require.NoError(t, err)
	assert.Contains(t, args(), "--dry-run")
}

func TestRunJudge_IsADryRunThatLeavesNothingBehind(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[{"name":"core","verdict":"pass","rulings":[]}]}`)
	_, err := runJudge(context.Background(), cli, JudgeInput{})
	require.NoError(t, err)
	assert.Contains(t, args(), "--dry-run")
}

func TestRunArch_InvokesTheLintVerb(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[]}`)
	_, err := runArch(context.Background(), cli, ArchInput{Project: "core"})
	require.NoError(t, err)
	assert.Equal(t, "lint --no-baseline-update --project core --json", strings.TrimSpace(args()))
}

func TestRunArch_PassesNoBaselineUpdate(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `{"projects":[]}`)
	_, err := runArch(context.Background(), cli, ArchInput{})
	require.NoError(t, err)
	assert.Contains(t, args(), "--no-baseline-update")
}

func lineWith(text, part string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, part) {
			return line
		}
	}
	return ""
}

func fakeCLIFailing(t *testing.T, message string) *executor.CLI {
	t.Helper()
	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "failing-gavel")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\necho '"+message+"' >&2\nexit 1\n"), 0o755))
	return executor.NewWithBinary(script, tmpDir)
}

const comparedProject = `{"name":"core","delta":{"has_previous":true,"new_count":2,"existing_count":3},"target_file":"core/a.go","findings":[
	{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"core/a.go","line":5,"message":"fresh one","fingerprint":"f1","status":"new"},
	{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"core/a.go","line":9,"message":"old one","fingerprint":"f2","status":"existing"},
	{"tool":"golangci-lint","rule_id":"govet","severity":"warning","file_path":"core/b.go","line":3,"message":"fresh elsewhere","fingerprint":"f3","status":"new"},
	{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"core/b.go","line":7,"message":"old elsewhere","fingerprint":"f4","status":"existing"},
	{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"core/c.go","line":1,"message":"old third","fingerprint":"f5","status":"existing"}
]}`

const allAcceptedProject = `{"name":"core","delta":{"has_previous":true,"new_count":0,"existing_count":2},"findings":[
	{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"core/a.go","line":9,"message":"old one","fingerprint":"f2","status":"existing"},
	{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"core/b.go","line":7,"message":"old elsewhere","fingerprint":"f4","status":"existing"}
]}`

const uncomparedProject = `{"name":"core","notes":[{"code":"no_baseline","text":"No baseline to compare with: every finding counts as new."}],"findings":[
	{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"core/a.go","line":5,"message":"first","fingerprint":"f1"},
	{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"core/a.go","line":9,"message":"second","fingerprint":"f2"}
]}`

func lintJSON(projects ...string) string {
	joined := ""
	for index, project := range projects {
		if index > 0 {
			joined += ","
		}
		joined += project
	}
	return `{"projects":[` + joined + `]}`
}

func TestRunFindings_ListsOnlyWhatIsNewAndCountsWhatIsAccepted(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, lintJSON(comparedProject)), FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "# New findings (2)")
	assert.Contains(t, result, "fresh one")
	assert.Contains(t, result, "fresh elsewhere")
	assert.NotContains(t, result, "old one")
	assert.Contains(t, result, "3 already accepted")
	assert.Contains(t, result, "include_accepted")
}

func TestRunFindings_IncludeAcceptedListsThemAfterTheNewOnes(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, lintJSON(comparedProject)), FindingsInput{IncludeAccepted: true})

	require.NoError(t, err)
	assert.Contains(t, result, "old one")
	assert.Contains(t, result, "old third")
	assert.Less(t, indexOf(result, "fresh elsewhere"), indexOf(result, "old one"))
	assert.Contains(t, result, "[already accepted]")
	assert.NotContains(t, lineWith(result, "fresh one"), "already accepted")
}

func TestRunFindings_WhenEverythingIsAcceptedItSaysThereIsNothingNew(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, lintJSON(allAcceptedProject)), FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No new findings (2 already accepted)")
	assert.NotContains(t, result, "No findings")
}

func TestRunFindings_NoFindingsAtAllIsNotTheSameAsNothingNew(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, lintJSON(`{"name":"core","findings":[]}`)), FindingsInput{})

	require.NoError(t, err)
	assert.Equal(t, "No findings.", result)
}

func TestRunFindings_WithoutABaselineEverythingCountsAsNewAndItSaysSo(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, lintJSON(uncomparedProject)), FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "# Findings (2)")
	assert.Contains(t, result, "Notes on core:\n  - No baseline to compare with: every finding counts as new.\n")
}

func TestRunFindings_FiltersApplyToTheAcceptedOnesToo(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, lintJSON(comparedProject)), FindingsInput{Rule: "unused"})

	require.NoError(t, err)
	assert.Contains(t, result, `No new finding matches rule "unused" (3 already accepted; 2 new without the filter).`)
	assert.NotContains(t, result, "No new findings (")
}

func TestRunFindings_WithoutAFilterNothingNewIsStillNoNewFindings(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, lintJSON(allAcceptedProject)), FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No new findings (2 already accepted).")
}

func TestRunLintFile_ReportsOnlyWhatIsNewInTheFileAndCountsTheAcceptedOnes(t *testing.T) {
	result, err := runLintFile(context.Background(), fakeCLI(t, lintJSON(comparedProject)), LintFileInput{File: "core/a.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "fresh one")
	assert.NotContains(t, result, "old one")
	assert.NotContains(t, result, "fresh elsewhere")
	assert.Contains(t, result, "1 already accepted")
}

func TestRunLintFile_IncludeAcceptedListsTheAcceptedOnesOfTheFile(t *testing.T) {
	result, err := runLintFile(context.Background(), fakeCLI(t, lintJSON(comparedProject)), LintFileInput{File: "core/a.go", IncludeAccepted: true})

	require.NoError(t, err)
	assert.Contains(t, result, "old one")
	assert.Contains(t, result, "[already accepted]")
	assert.NotContains(t, result, "old elsewhere")
}

func TestRunLintFile_NothingNewIsNotTheSameAsNoFindings(t *testing.T) {
	accepted, err := runLintFile(context.Background(), fakeCLI(t, lintJSON(allAcceptedProject)), LintFileInput{File: "core/a.go"})
	require.NoError(t, err)
	none, err := runLintFile(context.Background(), fakeCLI(t, lintJSON(`{"name":"core","findings":[]}`)), LintFileInput{File: "core/a.go"})
	require.NoError(t, err)

	assert.Contains(t, accepted, "No new findings in core/a.go (1 already accepted)")
	assert.Equal(t, "No findings in core/a.go", none)
}

func TestRunLintFile_WithoutABaselineEverythingCountsAsNewAndItSaysSo(t *testing.T) {
	result, err := runLintFile(context.Background(), fakeCLI(t, lintJSON(uncomparedProject)), LintFileInput{File: "core/a.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No baseline to compare with: every finding counts as new.")
	assert.Contains(t, result, "first")
	assert.Contains(t, result, "second")
}

func TestRunLintFile_ThePathIsTheOneTheCLIResolvedNotTheOneTheAgentTyped(t *testing.T) {
	for _, written := range []string{"core/a.go", "./core/a.go", "/work/space/core/a.go", "core//a.go", "core/../core/a.go"} {
		t.Run(written, func(t *testing.T) {
			result, err := runLintFile(context.Background(), fakeCLI(t, lintJSON(comparedProject)), LintFileInput{File: written})

			require.NoError(t, err)
			assert.Contains(t, result, "fresh one")
			assert.NotContains(t, result, "No findings")
		})
	}
}

func TestRunLintFile_ACLIThatDoesNotSayThePathGetsTheAgentsPathCleaned(t *testing.T) {
	withoutPath := `{"name":"core","findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":5,"message":"fresh one","status":"new"}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, lintJSON(withoutPath)), LintFileInput{File: "./core//a.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "fresh one")
}

func TestRunLintFile_APathTheCLIRefusesIsAnError(t *testing.T) {
	cli := fakeCLIFailing(t, "target file ../x.go is outside the workspace /w")

	_, err := runLintFile(context.Background(), cli, LintFileInput{File: "../x.go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "outside the workspace")
}

func TestRunLintFile_AskTheCLIWithoutTouchingThePath(t *testing.T) {
	assert.Equal(t, []string{"lint", "--no-baseline-update", "--target-file", "./core/a.go"}, lintFileArgs(LintFileInput{File: "./core/a.go"}))
	assert.Equal(t, []string{"lint", "--no-baseline-update", "--target-file", "core/a.go", "--project", "core"}, lintFileArgs(LintFileInput{File: "core/a.go", Project: "core"}))
}

func TestRunLintFile_AFileNoProjectCoversIsSaidAsTheCLISaysIt(t *testing.T) {
	cli := fakeCLIFailing(t, "no project covers the target file: docs/site.md")

	_, err := runLintFile(context.Background(), cli, LintFileInput{File: "docs/site.md"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no project covers the target file")
}

func TestRunLintFile_AFileNoBazelTargetBuildsIsAnAnswerNotAnError(t *testing.T) {
	message := "no Bazel target builds README.md: Gavel does not analyse it, and neither does CI. If it is code, add it to a target of its BUILD file and try again"

	document := `{"projects":[],"no_target_builds":{"file":"README.md","message":"` + message + `"}}`

	result, err := runLintFile(context.Background(), fakeCLIWithExitCode(t, document, 1), LintFileInput{File: "README.md"})

	require.NoError(t, err)
	assert.Equal(t, message, result)
}

func TestRunLintFile_AFileNobodyAnalysesIsAnAnswerNotAnError(t *testing.T) {
	message := "No analyzer of api-gateway looks at plain/x.txt: no finding is not a clean file."
	document := `{"projects":[],"nobody_analyses":{"file":"plain/x.txt","message":"` + message + `"}}`

	result, err := runLintFile(context.Background(), fakeCLIWithExitCode(t, document, 1), LintFileInput{File: "plain/x.txt"})

	require.NoError(t, err)
	assert.Equal(t, message, result)
}

func TestRunLintFile_AFailureThatWordsLookLikeNoTargetBuildsIsStillAnError(t *testing.T) {
	_, err := runLintFile(context.Background(), fakeCLIFailing(t, "no Bazel target builds README.md: say anything"), LintFileInput{File: "README.md"})

	require.Error(t, err)
}

func TestRunLintFile_AnyOtherFailureOfTheCLIStaysAnError(t *testing.T) {
	_, err := runLintFile(context.Background(), fakeCLIFailing(t, "error loading package 'pkg'"), LintFileInput{File: "pkg/a.go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error loading package")
}

func TestRunArch_AcceptedViolationsAreCountedAndNotListedBecauseTheRunOnlyListsTheNewOnes(t *testing.T) {
	onlyAccepted := `{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":true,"detail":"0 new"}],
		"newness":{"findings_compared":true,"violations_compared":true,"accepted_violations":2},
		"delta":{"has_previous":true,"existing_violations_count":2}}]}`

	result, err := runArch(context.Background(), fakeCLI(t, onlyAccepted), ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No new architecture violations (2 already accepted)")
	assert.NotContains(t, result, "No architecture violations found")
}

func TestRunArch_TheTitleAndTheListSayThatTheyAreTheNewOnes(t *testing.T) {
	someNew := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":1,"newness":{"findings_compared":true,"violations_compared":true,"new_violations":1,"accepted_violations":2},"rulings":[{"subtype":"architecture","passed":false,"detail":"3 violations (max 0)"}],
		"delta":{"has_previous":true,"new_violations_count":1,"existing_violations_count":2},
		"violations":[{"rule":"layers","source_pkg":"api","target_pkg":"domain","message":"forbidden","status":"new"}]}]}`

	result, err := runArch(context.Background(), fakeCLIWithExitCode(t, someNew, 1), ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "core — 1 new violation (2 already accepted)")
	assert.Contains(t, result, "layers: api → domain")
}

func TestRunArch_AFailedRulingWithOnlyAcceptedViolationsIsNotAnArchitectureThatWasNotEvaluated(t *testing.T) {
	onlyAccepted := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":0,"rulings":[{"subtype":"architecture","passed":false,"detail":"2 violations (max 0)"}],
		"newness":{"findings_compared":true,"violations_compared":true,"accepted_violations":2},
		"delta":{"has_previous":true,"existing_violations_count":2}}]}`

	result, err := runArch(context.Background(), fakeCLIWithExitCode(t, onlyAccepted, 1), ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No new architecture violations (2 already accepted)")
	assert.NotContains(t, result, "not evaluated")
}

func TestRunJudge_ACircleBetweenLayersIsNotAnArrowToNowhere(t *testing.T) {
	judgeJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":1,"newness":{"new_violations":1},"rulings":[{"subtype":"architecture","passed":false,"detail":"1 violation"}],"violations":[{"rule":"detect_cycles","source_pkg":"application,platform","target_pkg":"","message":"layers application, platform depend on one another in a circle: application -> platform (a.go:3 imports b), platform -> application (b.go:4 imports a)","status":"new"}]}]}`
	cli := fakeCLIWithExitCode(t, judgeJSON, 1)

	result, err := runJudge(context.Background(), cli, JudgeInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "detect_cycles: application,platform\n")
	assert.NotContains(t, result, "→ \n")
	assert.Contains(t, result, "depend on one another in a circle")
}

func TestRunLintFile_AnEmptyFileIsRefusedAndTheCLIIsNotRun(t *testing.T) {
	for _, file := range []string{"", "  "} {
		cli := fakeCLI(t, `{"projects":[]}`)

		result, err := runLintFile(context.Background(), cli, LintFileInput{File: file})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "file must not be empty")
		assert.Empty(t, result)
	}
}

func TestRunTrends_AnEmptyProjectIsRefusedAndTheCLIIsNotRun(t *testing.T) {
	cli := fakeCLI(t, `{"entries":[]}`)

	result, err := runTrends(context.Background(), cli, TrendsInput{Project: " "})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "project must not be empty")
	assert.Empty(t, result)
}
