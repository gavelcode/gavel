package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

const coverageJSON = `{"projects":[{"name":"core","verdict":"fail","coverage_percent":50.0,
	"rulings":[{"subtype":"coverage","passed":false,"detail":"50.0% coverage (min 90.0%)"}],
	"coverage_by_file":[
		{"file_path":"a.go","covered_lines":2,"total_lines":4,"percent":50.0,"covered":[1,2],"uncovered":[3,4]},
		{"file_path":"b.go","covered_lines":3,"total_lines":3,"percent":100.0,"covered":[1,2,3],"uncovered":[]}
	]}]}`

func TestFormatCoverage_NoFilter_ShowsPerFileTable(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(coverageJSON), &resp))

	out := formatCoverage(resp, nil)

	assert.Contains(t, out, "Coverage: 50.0%")
	assert.Contains(t, out, "a.go")
	assert.Contains(t, out, "50.0% (2/4)")
	assert.Contains(t, out, "b.go")
	assert.Contains(t, out, "100.0% (3/3)")
}

func TestFormatCoverage_WithFilter_ShowsOnlyMatchAndUncovered(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(coverageJSON), &resp))

	out := formatCoverage(resp, []string{"a.go"})

	assert.Contains(t, out, "a.go")
	assert.Contains(t, out, "50.0% (2/4)")
	assert.Contains(t, out, "uncovered: 3-4")
	assert.False(t, strings.Contains(out, "b.go"), "filtered-out file must not appear")
}

const coverageTreeJSON = `{"projects":[{"name":"core","verdict":"pass","coverage_percent":75.0,
	"rulings":[{"subtype":"coverage","passed":true,"detail":"75.0% coverage (min 70.0%)"}],
	"coverage_tree":{
		"path":"","covered_lines":9,"total_lines":12,"percent":75.0,
		"children":[
			{"path":"pkg","covered_lines":9,"total_lines":12,"percent":75.0,
			 "children":[
				{"path":"pkg/sub","covered_lines":5,"total_lines":8,"percent":62.5,
				 "files":[
					{"name":"a.go","covered_lines":3,"total_lines":4,"percent":75.0},
					{"name":"b.go","covered_lines":2,"total_lines":4,"percent":50.0}
				 ]},
				{"path":"pkg/other","covered_lines":4,"total_lines":4,"percent":100.0,
				 "files":[
					{"name":"c.go","covered_lines":4,"total_lines":4,"percent":100.0}
				 ]}
			 ]}
		]
	}}]}`

func TestFormatCoverage_WithTree_ShowsDirectoryHierarchy(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(coverageTreeJSON), &resp))

	out := formatCoverage(resp, nil)

	assert.Contains(t, out, "Coverage: 75.0%")
	assert.Contains(t, out, "pkg/sub")
	assert.Contains(t, out, "62.5%")
	assert.Contains(t, out, "pkg/other")
	assert.Contains(t, out, "100.0%")
	assert.Contains(t, out, "a.go")
	assert.Contains(t, out, "b.go")
	assert.Contains(t, out, "c.go")
}

func TestFormatCoverage_WithTree_FilterStillUsesFileBreakdown(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(coverageJSON), &resp))
	resp.Projects[0].CoverageTree = &judgeCoverageNode{
		Path: "", CoveredLines: 5, TotalLines: 7, Percent: 71.4,
	}

	out := formatCoverage(resp, []string{"a.go"})

	assert.Contains(t, out, "a.go")
	assert.Contains(t, out, "uncovered: 3-4")
}

const packagesJSON = `{"projects":[{"name":"core","verdict":"fail","coverage_percent":60.0,
	"coverage_by_file":[
		{"file_path":"core/a/x.go","covered_lines":1,"total_lines":2,"percent":50.0,"covered":[1],"uncovered":[2]},
		{"file_path":"core/a/sub/y.go","covered_lines":2,"total_lines":2,"percent":100.0,"covered":[1,2],"uncovered":[]},
		{"file_path":"core/b/z.go","covered_lines":1,"total_lines":2,"percent":50.0,"covered":[1],"uncovered":[2]}
	]}]}`

func TestValidateCoverageInput_PackagesAndFiles_Errors(t *testing.T) {
	err := validateCoverageInput(CoverageInput{
		Files:    []string{"core/a/x.go"},
		Packages: []string{"core/a/..."},
	})

	require.Error(t, err)
}

func TestValidateCoverageInput_OnlyOne_OK(t *testing.T) {
	require.NoError(t, validateCoverageInput(CoverageInput{Files: []string{"core/a/x.go"}}))
	require.NoError(t, validateCoverageInput(CoverageInput{Packages: []string{"core/a/..."}}))
	require.NoError(t, validateCoverageInput(CoverageInput{}))
}

func TestResolvePackages_Recursive_IncludesSubpackages(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(packagesJSON), &resp))

	files, err := resolvePackages(resp, []string{"core/a/..."})

	require.NoError(t, err)
	assert.Equal(t, []string{"core/a/sub/y.go", "core/a/x.go"}, files)
}

func TestResolvePackages_ExactPackage_ExcludesSubpackages(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(packagesJSON), &resp))

	files, err := resolvePackages(resp, []string{"core/a"})

	require.NoError(t, err)
	assert.Equal(t, []string{"core/a/x.go"}, files)
}

func TestResolvePackages_NoMatch_Errors(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(packagesJSON), &resp))

	_, err := resolvePackages(resp, []string{"core/nope/..."})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "core/nope/...")
}

const coverageDiffJSON = `{"projects":[{"name":"core","verdict":"pass","coverage_percent":80.0,
	"delta":{"has_previous":true,"new_count":0,"fixed_count":0,"baseline_has_coverage_by_file":true},
	"coverage_by_file":[
		{"file_path":"a.go","covered_lines":4,"total_lines":4,"percent":100.0,"covered":[1,2,3,4],"uncovered":[],"previous_percent":50.0,"coverage_delta":50.0},
		{"file_path":"b.go","covered_lines":1,"total_lines":2,"percent":50.0,"covered":[1],"uncovered":[2],"is_new":true},
		{"file_path":"c.go","covered_lines":2,"total_lines":2,"percent":100.0,"covered":[1,2],"uncovered":[],"previous_percent":100.0,"coverage_delta":0.0}
	]}]}`

func TestFormatCoverageDiff_ShowsChangedAndNewOnly(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(coverageDiffJSON), &resp))

	out := formatCoverageDiff(resp, nil)

	assert.Contains(t, out, "a.go")
	assert.Contains(t, out, "+50.0%")
	assert.Contains(t, out, "from baseline 50.0%")
	assert.Contains(t, out, "b.go")
	assert.Contains(t, out, "(new)")
	assert.False(t, strings.Contains(out, "c.go"), "unchanged file must be omitted")
}

func TestFormatCoverageDiff_NoPreviousBaseline(t *testing.T) {
	const firstRunJSON = `{"projects":[{"name":"core","verdict":"pass","coverage_percent":80.0,
		"coverage_by_file":[{"file_path":"a.go","covered_lines":2,"total_lines":2,"percent":100.0,"covered":[1,2],"uncovered":[]}]}]}`
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(firstRunJSON), &resp))

	out := formatCoverageDiff(resp, nil)

	assert.Contains(t, out, "No previous baseline")
}

func TestFormatCoverageDiff_WhenNoFileCouldBeComparedItSaysSo(t *testing.T) {
	const serverBaselineJSON = `{"projects":[{"name":"core","verdict":"pass","coverage_percent":80.0,
		"delta":{"has_previous":true,"new_count":0,"fixed_count":0,"baseline_has_coverage_by_file":false},
		"coverage_by_file":[{"file_path":"a.go","covered_lines":2,"total_lines":2,"percent":100.0,"covered":[1,2],"uncovered":[]}]}]}`
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(serverBaselineJSON), &resp))

	out := formatCoverageDiff(resp, nil)

	assert.NotContains(t, out, "No coverage changes since baseline.")
	assert.Contains(t, out, "The baseline has no coverage by file")
}

func TestFormatCoverageDiff_WhenTheRunHasNoCoverageByFileItIsNotTheBaselineThatLacksIt(t *testing.T) {
	const noRunCoverageJSON = `{"projects":[{"name":"core","verdict":"fail","coverage_percent":80.0,
		"delta":{"has_previous":true,"baseline_has_coverage_by_file":true}}]}`
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(noRunCoverageJSON), &resp))

	out := formatCoverageDiff(resp, nil)

	assert.Contains(t, out, "This run has no coverage by file")
	assert.NotContains(t, out, "The baseline has no coverage by file")
}

func TestFormatCoverageDiff_FilesAreTheOnlyOnesCompared(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(coverageDiffJSON), &resp))

	out := formatCoverageDiff(resp, []string{"b.go"})

	assert.Contains(t, out, "b.go")
	assert.NotContains(t, out, "a.go")
}

func TestRunCoverage_DiffWithFilesAppliesThem(t *testing.T) {
	result, err := runCoverageOn(t, coverageDiffJSON, CoverageInput{Diff: true, Files: []string{"b.go"}})

	require.NoError(t, err)
	assert.Contains(t, result, "b.go")
	assert.NotContains(t, result, "a.go")
}

func TestRunCoverage_DiffWithAPackageAppliesIt(t *testing.T) {
	document := `{"projects":[{"name":"core","verdict":"pass","coverage_percent":80.0,
		"delta":{"has_previous":true,"baseline_has_coverage_by_file":true},
		"coverage_by_file":[
			{"file_path":"x/a.go","covered_lines":1,"total_lines":2,"percent":50.0,"covered":[1],"uncovered":[2],"previous_percent":0.0,"coverage_delta":50.0},
			{"file_path":"y/b.go","covered_lines":1,"total_lines":2,"percent":50.0,"covered":[1],"uncovered":[2],"previous_percent":0.0,"coverage_delta":50.0}]}]}`

	result, err := runCoverageOn(t, document, CoverageInput{Diff: true, Packages: []string{"x"}})

	require.NoError(t, err)
	assert.Contains(t, result, "x/a.go")
	assert.NotContains(t, result, "y/b.go")
}

func TestRunCoverage_AFileOfAProjectThatWasNotMeasuredIsItsNotesNotATypo(t *testing.T) {
	document := `{"projects":[
		{"name":"core","verdict":"pass","coverage_percent":50.0,"coverage_by_file":[{"file_path":"a.go","covered_lines":2,"total_lines":4,"percent":50.0,"covered":[1,2],"uncovered":[3,4]}]},
		{"name":"web","verdict":"fail","notes":[{"code":"coverage_not_measured","text":"Coverage was not measured: 3 tests failed."}]}]}`
	for name, input := range map[string]CoverageInput{
		"files":    {Files: []string{"web/app.ts"}},
		"packages": {Packages: []string{"web/..."}},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := runCoverageOn(t, document, input)

			require.NoError(t, err)
			assert.Contains(t, result, "Notes on web:\n  - Coverage was not measured: 3 tests failed.\n")
			assert.Contains(t, result, "Coverage: not measured")
		})
	}
}

func TestResolvePackages_Deduplicates(t *testing.T) {
	var resp judgeResponse
	require.NoError(t, json.Unmarshal([]byte(packagesJSON), &resp))

	files, err := resolvePackages(resp, []string{"core/a/...", "core/a"})

	require.NoError(t, err)
	assert.Equal(t, []string{"core/a/sub/y.go", "core/a/x.go"}, files)
}

func TestFormatCoverage_ARulingNotEvaluatedIsNeverCalledPassed(t *testing.T) {
	resp := judgeResponse{Projects: []judgeProject{{Name: "core", Rulings: []judgeRuling{{Subtype: "coverage", Passed: true, State: "not_evaluated"}}}}}

	out := formatCoverage(resp, nil)

	assert.Contains(t, out, "Rule coverage: NOT EVALUATED")
	assert.NotContains(t, out, "PASS")
}

func runCoverageOn(t *testing.T, document string, input CoverageInput) (string, error) {
	t.Helper()
	return runCoverage(context.Background(), fakeCLI(t, document), input)
}

func TestRunCoverage_IncompleteCoverageIsSaidBeforeTheFigures(t *testing.T) {
	document := `{"projects":[{"name":"core","verdict":"fail","coverage_percent":50.0,"coverage_incomplete":true,"coverage_warning":"coverage is incomplete — some tests failed",
		"build_warning":"//core:lib failed to build",
		"rulings":[{"subtype":"tests","passed":false,"state":"failed","detail":"2 tests failed"}],
		"notes":[
			{"code":"tool_failed","text":"Analysis incomplete — bazel did not report: some targets failed to build; this is not a pass, and an absence of findings does not mean the code is clean."},
			{"code":"build_failed","text":"The bazel build had failures, so results may be incomplete and the verdict is unreliable: //core:lib failed to build."},
			{"code":"coverage_incomplete","text":"Coverage is incomplete — some tests failed: 2 tests failed."}]}]}`

	result, err := runCoverageOn(t, document, CoverageInput{})

	require.NoError(t, err)
	figures := indexOf(result, "Coverage: 50.0%")
	require.GreaterOrEqual(t, figures, 0)
	for _, said := range []string{"Coverage is incomplete — some tests failed", "//core:lib failed to build", "2 tests failed", "some targets failed to build"} {
		position := indexOf(result, said)
		require.GreaterOrEqual(t, position, 0, said)
		assert.Less(t, position, figures, said)
	}
}

func TestRunCoverage_AToolThatFailedDoesNotMakeTheCoverageIncomplete(t *testing.T) {
	document := `{"projects":[{"name":"core","verdict":"fail","coverage_percent":90.0,"coverage_incomplete":false,
		"notes":[{"code":"tool_failed","text":"Analysis incomplete — semgrep did not report: crashed; this is not a pass, and an absence of findings does not mean the code is clean."}]}]}`

	result, err := runCoverageOn(t, document, CoverageInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Coverage: 90.0%")
	assert.NotContains(t, result, "Coverage may be incomplete")
}

func TestRunCoverage_CompleteCoverageSaysNothingOfBeingIncomplete(t *testing.T) {
	result, err := runCoverageOn(t, `{"projects":[{"name":"core","verdict":"pass","coverage_percent":90.0,"rulings":[{"subtype":"tests","passed":true,"state":"passed","detail":""}]}]}`, CoverageInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "incomplete")
}

func TestRunCoverage_WithoutCoverageTheNoteSaysWhyAndTheAnswerDoesNotGuess(t *testing.T) {
	document := `{"projects":[{"name":"core","verdict":"fail","rulings":[{"subtype":"tests","passed":false,"state":"failed","detail":"3 tests failed"}],
		"notes":[{"code":"coverage_not_measured","text":"Coverage was not measured: 3 tests failed."}]}]}`

	result, err := runCoverageOn(t, document, CoverageInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Notes on core:\n  - Coverage was not measured: 3 tests failed.\n")
	assert.Contains(t, result, "Coverage: not measured\n")
	assert.Less(t, indexOf(result, "3 tests failed"), indexOf(result, "Coverage: not measured"))
	assert.NotContains(t, result, "0.0%")
}

func TestRunCoverage_AFileWithoutCoverageIsAnError(t *testing.T) {
	_, err := runCoverageOn(t, coverageJSON, CoverageInput{Files: []string{"a.go", "typo.go"}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `no coverage data for file "typo.go"`)
}

func TestRunCoverage_WhenNothingWasMeasuredThatIsTheAnswerWhateverFilesOrPackagesAreAsked(t *testing.T) {
	document := `{"projects":[{"name":"core","verdict":"fail","rulings":[],
		"notes":[{"code":"coverage_not_measured","text":"Coverage was not measured: the run produced no coverage data."}]}]}`
	for name, input := range map[string]CoverageInput{
		"files":    {Files: []string{"a.go"}},
		"packages": {Packages: []string{"core/..."}},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := runCoverageOn(t, document, input)

			require.NoError(t, err)
			assert.Contains(t, result, "Coverage was not measured: the run produced no coverage data.")
			assert.Contains(t, result, "Coverage: not measured")
			assert.NotContains(t, result, "typo")
		})
	}
}

func TestRunCoverage_FilesThatHaveCoverageAreAnswered(t *testing.T) {
	result, err := runCoverageOn(t, coverageJSON, CoverageInput{Files: []string{"a.go"}})

	require.NoError(t, err)
	assert.Contains(t, result, "uncovered: 3-4")
}

func TestRunCoverage_TheDiffSaysWhatItWasJudgedAgainst(t *testing.T) {
	document := `{"projects":[{"name":"core","judged_by":"local","gate_from":"gavel.yaml","verdict":"pass","coverage_percent":80.0,
		"delta":{"has_previous":true,"baseline_has_coverage_by_file":true},
		"coverage_by_file":[{"file_path":"a.go","covered_lines":1,"total_lines":2,"percent":50.0,"covered":[1],"uncovered":[2],"previous_percent":0.0,"coverage_delta":50.0}]}]}`

	result, err := runCoverageOn(t, document, CoverageInput{Diff: true})

	require.NoError(t, err)
	assert.Contains(t, result, "Judged with the quality gate of gavel.yaml and the baseline in .gavel/baseline.\n")
}

const oneMeasuredOneNotJSON = `{"projects":[
	{"name":"core","verdict":"pass","coverage_percent":50.0,"coverage_by_file":[
		{"file_path":"core/a/x.go","covered_lines":2,"total_lines":4,"percent":50.0,"covered":[1,2],"uncovered":[3,4]},
		{"file_path":"core/b/y.go","covered_lines":1,"total_lines":1,"percent":100.0,"covered":[1],"uncovered":[]}]},
	{"name":"web","verdict":"fail","notes":[{"code":"coverage_not_measured","text":"Coverage was not measured: 3 tests failed."}]}]}`

func TestRunCoverage_WhenAProjectWasNotMeasuredThePackagesStillFilterWhatWasAndNameWhatHasNoData(t *testing.T) {
	result, err := runCoverageOn(t, oneMeasuredOneNotJSON, CoverageInput{Packages: []string{"core/a", "web/..."}})

	require.NoError(t, err)
	assert.Contains(t, result, "core/a/x.go")
	assert.NotContains(t, result, "core/b/y.go")
	assert.Contains(t, result, `No coverage data for package "web/..."`)
}

func TestRunCoverage_WhenNoPackageMatchedAndAProjectWasNotMeasuredNoFileIsShownAndEachIsNamed(t *testing.T) {
	result, err := runCoverageOn(t, oneMeasuredOneNotJSON, CoverageInput{Packages: []string{"web/..."}})

	require.NoError(t, err)
	assert.NotContains(t, result, "core/a/x.go")
	assert.NotContains(t, result, "By file")
	assert.Contains(t, result, `No coverage data for package "web/..."`)
}

func TestRunCoverage_AMistypedFileIsNamedEvenWhenAnotherProjectWasNotMeasured(t *testing.T) {
	result, err := runCoverageOn(t, oneMeasuredOneNotJSON, CoverageInput{Files: []string{"core/a/x.go", "core/a/typo.go"}})

	require.NoError(t, err)
	assert.Contains(t, result, "core/a/x.go")
	assert.NotContains(t, result, "core/b/y.go")
	assert.Contains(t, result, `No coverage data for file "core/a/typo.go"`)
}

func TestRunCoverage_TheRulingsOfTheCoverageSayWhoseGateTheyAre(t *testing.T) {
	document := `{"projects":[{"name":"core","judged_by":"local","gate_from":"gavel.yaml","verdict":"fail","coverage_percent":50.0,
		"rulings":[{"subtype":"coverage","passed":false,"detail":"50.0% coverage (min 90.0%)"}]}]}`

	result, err := runCoverageOn(t, document, CoverageInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Judged with the quality gate of gavel.yaml and the baseline in .gavel/baseline.\n")
	assert.Less(t, indexOf(result, "Judged with"), indexOf(result, "Rule coverage"))
}

func TestRunCoverage_AFileOrAPackageIsTakenAsTheWorkspaceWritesItOrAsAPathOfItDoes(t *testing.T) {
	workspace := t.TempDir()
	script := filepath.Join(workspace, "fake-gavel")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ncat <<'ENDJSON'\n"+packagesJSON+"\nENDJSON\n"), 0o755))
	cli := executor.NewWithBinary(script, workspace)
	cases := map[string]CoverageInput{
		"dot slash file":    {Files: []string{"./core/a/x.go"}},
		"absolute file":     {Files: []string{filepath.Join(workspace, "core/a/x.go")}},
		"dot slash package": {Packages: []string{"./core/a"}},
		"absolute package":  {Packages: []string{filepath.Join(workspace, "core/a")}},
		"dot slash tree":    {Packages: []string{"./core/a/..."}},
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := runCoverage(context.Background(), cli, input)

			require.NoError(t, err)
			assert.Contains(t, result, "core/a/x.go")
			assert.NotContains(t, result, "No coverage data")
		})
	}
}

func TestRunCoverage_ARulingWithoutDetailDoesNotEndInADash(t *testing.T) {
	document := `{"projects":[{"name":"core","verdict":"pass","coverage_percent":95.0,
		"rulings":[{"subtype":"coverage","passed":true,"detail":""}]}]}`

	result, err := runCoverageOn(t, document, CoverageInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Rule coverage: PASS\n")
	assert.NotContains(t, result, "PASS —")
}
