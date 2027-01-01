package mcp_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/userinterface/mcp"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func TestFormatJudgeOutput_PassingVerdict(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"coverage_percent":85.3,"rulings":[{"subtype":"findings","passed":true,"detail":"0 findings"}]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "core — PASS")
	assert.Contains(t, result, "Coverage: 85.3%")
	assert.Contains(t, result, "findings: PASS")
}

func TestFormatJudgeOutput_FailingVerdict(t *testing.T) {
	input := []byte(`{"projects":[{"name":"cli","verdict":"fail","findings_count":5,"violations_count":2,"newness":{"new_violations":2},"rulings":[{"subtype":"findings","passed":false,"detail":"5 > 0"}]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "cli — FAIL")
	assert.Contains(t, result, "Findings: 5")
	assert.Contains(t, result, "Architecture violations: 2")
	assert.Contains(t, result, "Quality gate FAILED")
	assert.NotContains(t, result, "Fix the findings above")
}

func TestFormatJudgeOutput_AnOutcomeThatIsNotPassDoesNotApprove(t *testing.T) {
	input := []byte(`{"projects":[{"name":"cli","verdict":"warning","findings_count":0,"violations_count":0,"rulings":[]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "cli — FAIL")
}

func judged(output []byte, exitCode int) executor.Outcome {
	return executor.Outcome{Stdout: string(output), ExitCode: exitCode}
}

func TestFormatJudgeOutput_ADocumentThatIsNotTheAnswerIsAnErrorThatSaysSo(t *testing.T) {
	_, err := formatJudgeOutput(t, judged([]byte(`[1]`), 0))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavel judge")
}

func TestFormatJudgeOutput_TheVerdictIsTheOneOfTheProjectsNotTheExitCode(t *testing.T) {
	input := []byte(`{"projects":[{"name":"cli","verdict":"fail","findings_count":5,"violations_count":0,"rulings":[{"subtype":"findings","passed":false,"detail":"5 > 0"}]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "cli — FAIL")
	assert.Contains(t, result, "Quality gate FAILED")
}

func TestFormatJudgeOutput_ApprovedProjectsAndABadEndAreAnErrorNotAVerdict(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[]}]}`)
	outcome := executor.Outcome{Stdout: string(input), Stderr: "write verdict: permission denied\n", ExitCode: 1}

	result, err := formatJudgeOutput(t, outcome)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write verdict: permission denied")
	assert.Contains(t, err.Error(), "exit status 1")
	assert.NotContains(t, result, "PASS")
}

func TestFormatJudgeOutput_AFailedProjectWithABadEndIsTheVerdictOfTheJSON(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","verdict":"fail","findings_count":1,"violations_count":0,"rulings":[]},{"name":"cli","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "core — FAIL")
	assert.Contains(t, result, "cli — PASS")
	assert.Contains(t, result, "Quality gate FAILED")
}

func TestFormatJudgeOutput_NoProjectIsNotAVerdict(t *testing.T) {
	_, err := formatJudgeOutput(t, judged([]byte(`{"projects":[]}`), 0))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no project")
}

func TestJudgeArgs_DefaultsToADryRunThatLeavesNothingBehind(t *testing.T) {
	assert.Equal(t, []string{"judge", "--dry-run", "--json"}, judgeArgs(t, mcp.JudgeInput{}))
}

func TestJudgeArgs_AllFlags(t *testing.T) {
	args := judgeArgs(t, mcp.JudgeInput{Project: "core"})

	assert.Equal(t, []string{"judge", "--dry-run", "--project", "core", "--json"}, args)
}

func TestFormatJudgeOutput_ARulingNotEvaluatedIsNeverCalledPassed(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"coverage","passed":true,"state":"not_evaluated","detail":""},{"subtype":"findings","passed":true,"state":"passed","detail":""}]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "coverage: NOT EVALUATED")
	assert.Contains(t, result, "findings: PASS")
}

func TestFormatJudgeOutput_TheTestsOfARunThatRanNoneAreNotEvaluated(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[{"subtype":"tests","passed":true,"state":"not_evaluated","detail":""}]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "tests: NOT EVALUATED")
	assert.NotContains(t, result, "tests: PASS")
}

const judgedWithServerGate = `"judged_by":"local","gate_from":"server","server_url":"https://gavel.example"`

func judgeJSON(project string) []byte {
	return []byte(`{"projects":[` + project + `]}`)
}

func TestFormatJudgeOutput_ListsWhatIsNewWithFileAndLineAndCountsWhatIsAccepted(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail",` + judgedWithServerGate + `,"findings_count":3,"violations_count":1,"newness":{"findings_compared":true,"violations_compared":true,"new_findings":2,"accepted_findings":1,"new_violations":1,"accepted_violations":2},
		"rulings":[{"subtype":"code_quality","passed":false,"state":"failed","detail":"2 errors (max 0)","failed_for_what_is_new":true}],
		"delta":{"has_previous":true,"new_count":2,"fixed_count":0,"existing_count":1,"new_violations_count":1,"existing_violations_count":2},
		"findings":[
			{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"core/b.go","line":9,"message":"unchecked error","status":"new"},
			{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"core/a.go","line":3,"message":"unused var","status":"existing"},
			{"tool":"golangci-lint","rule_id":"govet","severity":"error","file_path":"core/a.go","line":12,"message":"shadow","status":"new"}],
		"violations":[{"rule":"layers","source_pkg":"api","target_pkg":"domain","message":"forbidden","status":"new"}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "core — FAIL")
	assert.Contains(t, result, "2 new findings, 1 new architecture violation; already accepted: 1 finding, 2 violations")
	assert.Contains(t, result, "core/a.go:12 [error] shadow (golangci-lint:govet)")
	assert.Contains(t, result, "core/b.go:9 [error] unchecked error (golangci-lint:errcheck)")
	assert.NotContains(t, result, "unused var", "what is already accepted is not listed")
	assert.Contains(t, result, "layers: api → domain")
	assert.Less(t, indexOf(result, "core/a.go:12"), indexOf(result, "core/b.go:9"), "new findings are ordered by file and line")
	assert.Contains(t, result, "code_quality: FAIL — 2 errors (max 0)")
	assert.Contains(t, result, "Fix everything listed as new")
	assert.Contains(t, result, "already accepted")
}

func TestFormatJudgeOutput_SaysAgainstWhatItWasJudged(t *testing.T) {
	tests := map[string]struct {
		project string
		want    string
	}{
		"the gate and the baseline of the server": {
			project: `{"name":"core","verdict":"pass",` + judgedWithServerGate + `,"rulings":[]}`,
			want:    "Judged with the quality gate and the baseline of https://gavel.example, the ones CI uses. Nothing was sent.",
		},
		"the gate of gavel.yaml because the server has none": {
			project: `{"name":"core","verdict":"pass","judged_by":"local","gate_from":"gavel.yaml","server_url":"https://gavel.example","rulings":[]}`,
			want:    "Judged with the quality gate of gavel.yaml, because https://gavel.example has none for this project, and with the baseline of https://gavel.example. Nothing was sent.",
		},
		"no gate at all": {
			project: `{"name":"core","verdict":"pass","judged_by":"local","gate_from":"none","rulings":[]}`,
			want:    "Judged without a quality gate: nothing was demanded.",
		},
		"gavel.yaml and the local baseline": {
			project: `{"name":"core","verdict":"pass","judged_by":"local","gate_from":"gavel.yaml","rulings":[]}`,
			want:    "Judged with the quality gate of gavel.yaml and the baseline in .gavel/baseline.",
		},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := formatJudgeOutput(t, judged(judgeJSON(testCase.project), 0))

			require.NoError(t, err)
			assert.Contains(t, result, testCase.want)
		})
	}
}

func TestFormatJudgeOutput_WithoutABaselineEverythingCountsAsNewAndItSaysSo(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml","findings_count":1,"violations_count":0,
		"notes":[{"code":"no_baseline","text":"No baseline to compare with: every finding counts as new."}],
		"rulings":[{"subtype":"code_quality","passed":false,"state":"failed","detail":"1 errors (max 0)"}],
		"findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"core/a.go","line":3,"message":"unchecked error"}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "Notes on core:\n  - No baseline to compare with: every finding counts as new.\n")
	assert.Contains(t, result, "core/a.go:3 [error] unchecked error")
	assert.NotContains(t, result, "already accepted:")
}

func TestFormatJudgeOutput_AnAbsoluteRunSaysNothingWasComparedAndListsNothingAsNew(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml","findings_count":1,"violations_count":2,
		"newness":{"findings_compared":false,"findings_comparison":"absolute","new_findings":0,"accepted_findings":0,"violations_compared":false,"violations_comparison":"absolute","new_violations":0,"accepted_violations":0},
		"notes":[{"code":"absolute_run","text":"Not compared: absolute run, so nothing counts as new or accepted."}],
		"rulings":[{"subtype":"code_quality","passed":false,"state":"failed","detail":"1 errors (max 0)"}],
		"findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"core/a.go","line":3,"message":"unchecked error"}],
		"violations":[{"rule":"layer","source_pkg":"api","target_pkg":"domain","message":"api imports domain"}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "Findings: 1 (not compared: absolute run)")
	assert.Contains(t, result, "Architecture violations: 2 (not compared: absolute run)")
	assert.Contains(t, result, "Not compared: absolute run")
	assert.NotContains(t, result, "No baseline to compare with")
	assert.NotContains(t, result, "New findings (")
	assert.NotContains(t, result, "core/a.go:3")
}

func TestFormatJudgeOutput_ListsAtMostFiftyNewOnesAndSaysWhereTheRestAre(t *testing.T) {
	var findings []string
	for line := 1; line <= 60; line++ {
		findings = append(findings, fmt.Sprintf(`{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":%d,"message":"m%d","status":"new"}`, line, line))
	}
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml","findings_count":60,"violations_count":0,"rulings":[],
		"delta":{"has_previous":true,"new_count":60,"existing_count":0},"findings":[` + strings.Join(findings, ",") + `]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "core/a.go:50 ")
	assert.NotContains(t, result, "core/a.go:51 ")
	assert.Contains(t, result, "10 more new findings: gavel_findings lists them all")
}

func TestFormatJudgeOutput_TheListCountsFindingsAndViolationsTogether(t *testing.T) {
	var findings, violations []string
	for line := 1; line <= 48; line++ {
		findings = append(findings, fmt.Sprintf(`{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":%d,"message":"m","status":"new"}`, line))
	}
	for index := 1; index <= 5; index++ {
		violations = append(violations, fmt.Sprintf(`{"rule":"layers","source_pkg":"s%d","target_pkg":"t","message":"x","status":"new"}`, index))
	}
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml","rulings":[],
		"delta":{"has_previous":true,"new_count":48},"findings":[` + strings.Join(findings, ",") + `],"violations":[` + strings.Join(violations, ",") + `]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "s2 → t")
	assert.NotContains(t, result, "s3 → t")
	assert.Contains(t, result, "3 more new architecture violations: gavel_arch lists them all")
}

func TestFormatJudgeOutput_NoTreesOfFindingsNorOfCoverage(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"pass","findings_count":3,"violations_count":0,"coverage_percent":80.0,
		"coverage_tree":{"path":"","covered_lines":8,"total_lines":10,"percent":80.0,"children":[{"path":"pkg","covered_lines":8,"total_lines":10,"percent":80.0}]},
		"findings_tree":{"path":"","count":3,"children":[{"path":"pkg","count":3}]}}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.NotContains(t, result, "by directory")
	assert.Contains(t, result, "Coverage: 80.0%")
}

func TestFormatJudgeOutput_TheAdviceNamesEveryRuleThatFailedAndSaysToFixWhatIsNewOnlyForTheOnesThatCountIt(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml","coverage_percent":70.0,
		"rulings":[{"subtype":"coverage","passed":false,"state":"failed","detail":"70.0% (min 80.0%)"},{"subtype":"license","passed":false,"state":"failed","detail":"1 denied"},{"subtype":"code_quality","passed":false,"state":"failed","detail":"1 new","failed_for_what_is_new":true}],
		"newness":{"findings_compared":true,"findings_comparison":"compared","new_findings":1},
		"findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":1,"message":"fresh","status":"new"}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "Quality gate FAILED by coverage, license, code_quality.")
	assert.Contains(t, result, "Fix everything listed as new above, which is what code_quality failed for")
	assert.Contains(t, result, "coverage, license do not fail because of new findings: see their rulings above.")
}

func TestFormatJudgeOutput_ARuleThatDoesNotSayItFailedForWhatIsNewIsNotAskedToBeFixedWithIt(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml",
		"rulings":[{"subtype":"license","passed":false,"state":"failed","detail":"1 denied"}],
		"newness":{"findings_compared":true,"findings_comparison":"compared","new_findings":1},
		"findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":1,"message":"fresh","status":"new"}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.NotContains(t, result, "Fix everything listed as new")
	assert.Contains(t, result, "license does not fail because of new findings: see its ruling above.")
}

func TestFormatJudgeOutput_ARuleThatFailedForWhatIsNewIsTheOneToFixItWith(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml",
		"rulings":[{"subtype":"code_quality","passed":false,"state":"failed","detail":"1 new","failed_for_what_is_new":true}],
		"newness":{"findings_compared":true,"findings_comparison":"compared","new_findings":1},
		"findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":1,"message":"fresh","status":"new"}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "Quality gate FAILED by code_quality.")
	assert.NotContains(t, result, "does not fail because of new findings")
}

func TestFormatJudgeOutput_AFailureWithNothingNewPointsAtTheRuleThatFailed(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml","coverage_percent":70.0,
		"rulings":[{"subtype":"coverage","passed":false,"state":"failed","detail":"70.0% (min 80.0%)"}],
		"delta":{"has_previous":true,"new_count":0,"existing_count":4},
		"findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":1,"message":"old","status":"existing"}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "Quality gate FAILED")
	assert.Contains(t, result, "No finding or violation is new")
	assert.Contains(t, result, "coverage")
	assert.NotContains(t, result, "Fix everything listed as new")
}

func TestFormatJudgeOutput_AnIncompleteAnalysisIsNotAPass(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"pass","judged_by":"local","gate_from":"gavel.yaml","rulings":[],"analysis_incomplete":true,
		"notes":[{"code":"tool_incomplete","text":"Analysis incomplete — golangci-lint analysed only part of the project: timed out after 300s; this is not a pass, and an absence of findings does not mean the code is clean."}]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "Analysis incomplete")
	assert.Contains(t, result, "this is not a pass")
	assert.Contains(t, result, "timed out after 300s")
}

func TestFormatJudgeOutput_AcceptedViolationsAreCountedFromTheDeltaBecauseTheRunOnlyListsTheNewOnes(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"pass","judged_by":"local","gate_from":"gavel.yaml","findings_count":0,"violations_count":0,"rulings":[],
		"newness":{"findings_compared":true,"violations_compared":true,"accepted_violations":3},
		"delta":{"has_previous":true,"new_count":0,"existing_count":0,"existing_violations_count":3}}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "already accepted: 0 findings, 3 violations")
	assert.Contains(t, result, "Architecture violations: 3 (0 new)")
}

func TestFormatJudgeOutput_AKindTheBaselineDoesNotKnowIsNotCountedAsZeroAccepted(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[],
		"newness":{"findings_compared":true,"findings_comparison":"compared","violations_comparison":"no_baseline","accepted_findings":12}}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "already accepted: 12 findings, violations unknown")
	assert.NotContains(t, result, "0 violations")
}

const twoFilesOneViolation = `"violations":[
	{"id":"layer:api:domain","rule":"layers","source_pkg":"api","target_pkg":"domain","message":"api/a.go imports domain","status":"new"},
	{"id":"layer:api:domain","rule":"layers","source_pkg":"api","target_pkg":"domain","message":"api/b.go imports domain","status":"new"}]`

func TestFormatJudgeOutput_AViolationInTwoFilesIsOneNewViolationInEveryCount(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"fail","findings_count":0,"violations_count":1,"rulings":[],
		"newness":{"findings_compared":true,"violations_compared":true,"new_violations":1,"accepted_violations":10},` + twoFilesOneViolation + `}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "Architecture violations: 11 (1 new)")
	assert.Contains(t, result, "0 new findings, 1 new architecture violation; already accepted: 0 findings, 10 violations")
	assert.Contains(t, result, "New architecture violations (1):")
	assert.Equal(t, 1, strings.Count(result, "  layers: api → domain"))
	assert.Contains(t, result, "api/a.go imports domain")
	assert.Contains(t, result, "api/b.go imports domain")
}

func TestRunArch_AViolationInTwoFilesIsOneNewViolation(t *testing.T) {
	archJSON := `{"projects":[{"name":"core","verdict":"fail","findings_count":0,"violations_count":1,"rulings":[{"subtype":"architecture","passed":false,"detail":"11 violations"}],
		"newness":{"findings_compared":true,"violations_compared":true,"new_violations":1,"accepted_violations":10},` + twoFilesOneViolation + `}]}`

	result, err := runArch(t, fakeCLIWithExitCode(t, archJSON, 1), mcp.ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "core — 1 new violation (10 already accepted)")
	assert.Equal(t, 1, strings.Count(result, "  layers: api → domain"))
	assert.Contains(t, result, "api/a.go imports domain")
	assert.Contains(t, result, "api/b.go imports domain")
}

func TestFormatJudgeOutput_CoverageThatWasNotMeasuredIsNotSaidAsZero(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"rulings":[]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "Coverage: not measured")
	assert.NotContains(t, result, "0.0%")
}

func TestFormatJudgeOutput_CoverageIsWrittenRoundedDownToATenth(t *testing.T) {
	input := judgeJSON(`{"name":"core","verdict":"pass","findings_count":0,"violations_count":0,"coverage_percent":66.69,"rulings":[]}`)

	result, err := formatJudgeOutput(t, judged(input, 0))

	require.NoError(t, err)
	assert.Contains(t, result, "Coverage: 66.6%")
}

func TestFormatJudgeOutput_WhetherTheAnalysisIsIncompleteIsWhatTheApplicationSaidNotWhatTheNotesLookLike(t *testing.T) {
	said := judgeJSON(`{"name":"core","verdict":"pass","judged_by":"local","gate_from":"gavel.yaml","rulings":[],"analysis_incomplete":true}`)
	notSaid := judgeJSON(`{"name":"core","verdict":"pass","judged_by":"local","gate_from":"gavel.yaml","rulings":[],"analysis_incomplete":false,
		"notes":[{"code":"tool_failed","text":"Analysis incomplete — x did not report."}]}`)

	withSaid, err := formatJudgeOutput(t, judged(said, 0))
	require.NoError(t, err)
	withoutSaid, err := formatJudgeOutput(t, judged(notSaid, 0))
	require.NoError(t, err)

	assert.Contains(t, withSaid, "comes from an incomplete analysis")
	assert.NotContains(t, withoutSaid, "comes from an incomplete analysis")
}

func TestFormatJudgeOutput_WithSeveralProjectsTheAdviceNamesTheProjectOfEachFailedRule(t *testing.T) {
	input := []byte(`{"projects":[
		{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml",
		 "rulings":[{"subtype":"code_quality","passed":false,"state":"failed","detail":"1 new","failed_for_what_is_new":true},{"subtype":"coverage","passed":false,"state":"failed","detail":"70% (min 80%)"}],
		 "newness":{"findings_compared":true,"findings_comparison":"compared","new_findings":1},
		 "findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":1,"message":"fresh","status":"new"}]},
		{"name":"api","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml",
		 "rulings":[{"subtype":"code_quality","passed":false,"state":"failed","detail":"1 new","failed_for_what_is_new":true}],
		 "newness":{"findings_compared":true,"findings_comparison":"compared","new_findings":1},
		 "findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"api/a.go","line":1,"message":"fresh","status":"new"}]}]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Contains(t, result, "Quality gate FAILED by code_quality of core, coverage of core, code_quality of api.")
	assert.Contains(t, result, "which is what code_quality of core, code_quality of api failed for")
	assert.Contains(t, result, "coverage of core does not fail because of new findings")
	assert.NotContains(t, result, "code_quality, code_quality")
}

func TestFormatJudgeOutput_TheFiftyListedAreTheMostSeriousWhateverTheFile(t *testing.T) {
	var findings []string
	for line := 1; line <= 55; line++ {
		findings = append(findings, fmt.Sprintf(`{"tool":"t","rule_id":"r","severity":"warning","file_path":"core/a.go","line":%d,"message":"w","status":"new"}`, line))
	}
	for line := 1; line <= 10; line++ {
		findings = append(findings, fmt.Sprintf(`{"tool":"t","rule_id":"r","severity":"error","file_path":"core/z.go","line":%d,"message":"e","status":"new"}`, line))
	}
	violations := `{"rule":"layers","source_pkg":"s1","target_pkg":"t","message":"x","status":"new"}`
	input := judgeJSON(`{"name":"core","verdict":"fail","judged_by":"local","gate_from":"gavel.yaml","rulings":[],
		"delta":{"has_previous":true,"new_count":65},"findings":[` + strings.Join(findings, ",") + `],"violations":[` + violations + `]}`)

	result, err := formatJudgeOutput(t, judged(input, 1))

	require.NoError(t, err)
	assert.Equal(t, 10, strings.Count(result, "[error]"))
	assert.Equal(t, 39, strings.Count(result, "[warning]"))
	assert.Contains(t, result, "s1 → t")
	assert.Contains(t, result, "16 more new findings: gavel_findings lists them all")
}
