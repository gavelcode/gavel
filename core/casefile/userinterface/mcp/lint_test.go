package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLintFiltering(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"main.go","line":10,"message":"unused var","fingerprint":"fp1"},
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"other.go","line":5,"message":"unchecked error","fingerprint":"fp2"},
		{"tool":"golangci-lint","rule_id":"govet","severity":"warning","file_path":"main.go","line":20,"message":"shadow","fingerprint":"fp3","status":"new"}
	]}]}`)

	var resp lintResponse
	require.NoError(t, json.Unmarshal(input, &resp))

	var matched []lintFinding
	for _, p := range resp.Projects {
		for _, f := range p.Findings {
			if f.FilePath == "main.go" {
				matched = append(matched, f)
			}
		}
	}

	require.Len(t, matched, 2)
	assert.Equal(t, 10, matched[0].Line)
	assert.Equal(t, 20, matched[1].Line)
	assert.Equal(t, "new", matched[1].Status)
}

func TestLintFiltering_NoMatches(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"other.go","line":10,"message":"x","fingerprint":"fp1"}
	]}]}`)

	var resp lintResponse
	require.NoError(t, json.Unmarshal(input, &resp))

	var matched []lintFinding
	for _, p := range resp.Projects {
		for _, f := range p.Findings {
			if f.FilePath == "main.go" {
				matched = append(matched, f)
			}
		}
	}

	assert.Empty(t, matched)
}

const failedBuildProject = `{"name":"core","findings":[],"violations_count":0,"violations":[],"analysis_incomplete":true,"notes":[{"code":"tool_failed","text":"Analysis incomplete — bazel did not report: some targets failed to build, so they were not analyzed; this is not a pass, and an absence of findings does not mean the code is clean."}]}`

const degradedProject = `{"name":"core","findings":[],"violations_count":0,"analysis_incomplete":true,"notes":[{"code":"tool_incomplete","text":"Analysis incomplete — golangci-lint analysed only part of the project: timed out after 300s; this is not a pass, and an absence of findings does not mean the code is clean."}]}`

func TestRunLintFile_AnIncompleteAnalysisIsNotReportedAsNoFindings(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[`+failedBuildProject+`]}`, 1)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "Analysis incomplete")
	assert.Contains(t, result, "some targets failed to build")
	assert.Contains(t, result, "core")
}

func TestRunLintFile_TheIncompleteNoticeComesBeforeTheFindingsThatWereFound(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"main.go","line":10,"message":"unused var","fingerprint":"fp1"}],"notes":[{"code":"tool_failed","text":"Analysis incomplete — bazel did not report: some targets failed to build; this is not a pass, and an absence of findings does not mean the code is clean."}]}]}`, 1)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "Analysis incomplete")
	assert.Less(t, indexOf(result, "Analysis incomplete"), indexOf(result, "unused var"))
	assert.Contains(t, result, "unused var")
}

func TestRunLintFile_ADegradedToolIsIncompleteToo(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+degradedProject+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "timed out after 300s")
}

func TestRunLintFile_ACompleteAnalysisWithoutFindingsStillSaysSo(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[{"name":"core","findings":[]}]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No findings in main.go")
	assert.NotContains(t, result, "incomplete")
}

func TestRunFindings_AnIncompleteAnalysisIsNotReportedAsNoFindings(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[`+failedBuildProject+`]}`, 1)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "Analysis incomplete")
	assert.Contains(t, result, "some targets failed to build")
}

func TestRunFindings_TheIncompleteNoticeComesBeforeTheFindingsThatWereFound(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"main.go","line":10,"message":"unused var","fingerprint":"fp1"}],"notes":[{"code":"tool_failed","text":"Analysis incomplete — bazel did not report: some targets failed to build; this is not a pass, and an absence of findings does not mean the code is clean."}]}]}`, 1)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Analysis incomplete")
	assert.Less(t, indexOf(result, "Analysis incomplete"), indexOf(result, "# Findings"))
}

func TestRunArch_AnIncompleteAnalysisIsNotReportedAsNoViolations(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[`+failedBuildProject+`]}`, 1)

	result, err := runArch(context.Background(), cli, ArchInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No architecture violations")
	assert.Contains(t, result, "Analysis incomplete")
	assert.Contains(t, result, "some targets failed to build")
}

func TestRunArch_TheIncompleteNoticeComesBeforeTheViolationsThatWereFound(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[{"name":"core","violations_count":1,"newness":{"new_violations":1},"violations":[{"rule":"layer","source_pkg":"api","target_pkg":"domain","message":"forbidden"}],"notes":[{"code":"tool_failed","text":"Analysis incomplete — bazel did not report: some targets failed to build; this is not a pass, and an absence of findings does not mean the code is clean."}]}]}`, 1)

	result, err := runArch(context.Background(), cli, ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Analysis incomplete")
	assert.Less(t, indexOf(result, "Analysis incomplete"), indexOf(result, "layer"))
}

func indexOf(text, part string) int { return strings.Index(text, part) }

const violationOfThePackage = `{"id":"application-imports-domain-only:order:db","rule":"application-imports-domain-only","source_pkg":"internal/application/order","target_pkg":"internal/infrastructure/db","message":"internal/application/order/order.go imports internal/infrastructure/db (layer infrastructure denied by rule application-imports-domain-only)","status":"new"}`

const violationOfAnotherPackage = `{"id":"domain-isolation:order","rule":"domain-isolation","source_pkg":"internal/domain/order","target_pkg":"internal/application/order","message":"other","status":"new"}`

const withoutBaselines = `{"code":"no_baseline","text":"No baseline to compare with: every finding counts as new."},{"code":"no_architecture_baseline","text":"No baseline of the architecture to compare with: every violation counts as new."}`

func lintViolationsProject(name string, compared bool, existing int, violations ...string) string {
	notes := ""
	if !compared {
		notes = withoutBaselines
	}
	return fmt.Sprintf(`{"name":%q,"delta":{"has_previous":%t,"existing_violations_count":%d},"newness":{"findings_compared":%t,"violations_compared":%t,"new_violations":%d,"accepted_violations":%d},"notes":[%s],"findings":[],"violations":[%s]}`,
		name, compared, existing, compared, compared, len(violations), existing, notes, strings.Join(violations, ","))
}

func TestRunLintFile_AnArchitectureViolationOfThePackageOfTheFileIsListed(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 0, violationOfThePackage, violationOfAnotherPackage)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings in")
	assert.Contains(t, result, "No new findings in internal/application/order/order.go")
	assert.Contains(t, result, "New architecture violations of its package (1):")
	assert.Contains(t, result, "  application-imports-domain-only: internal/application/order → internal/infrastructure/db\n")
	assert.Contains(t, result, "    internal/application/order/order.go imports internal/infrastructure/db")
	assert.NotContains(t, result, "domain-isolation")
}

func TestRunLintFile_TheViolationsFollowTheFindings(t *testing.T) {
	project := `{"name":"core","delta":{"has_previous":true},"newness":{"findings_compared":true,"violations_compared":true,"new_violations":1},"findings":[{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"internal/application/order/order.go","line":10,"message":"unused var","fingerprint":"fp1","status":"new"}],"violations":[` + violationOfThePackage + `]}`
	cli := fakeCLI(t, `{"projects":[`+project+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Less(t, indexOf(result, "unused var"), indexOf(result, "New architecture violations of its package"))
}

func TestRunLintFile_WithoutABaselineTheViolationsAreNotCalledNewAndTheNoteIsGiven(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", false, 0, violationOfThePackage)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No baseline of the architecture to compare with: every violation counts as new.")
	assert.Contains(t, result, "Architecture violations of its package (1):")
	assert.NotContains(t, result, "New architecture violations")
}

func TestRunLintFile_TheViolationsOfTheRootPackageAreThoseOfTheRootFile(t *testing.T) {
	root := `{"id":"r:root","rule":"r","source_pkg":".","target_pkg":"internal/x","message":"m","status":"new"}`
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 0, root)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "New architecture violations of its package (1):")
}

func TestRunLintFile_TheSameViolationOfTwoProjectsIsListedOnce(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 0, violationOfThePackage)+`,`+lintViolationsProject("cli", true, 0, violationOfThePackage)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "New architecture violations of its package (1):")
	assert.Equal(t, 1, strings.Count(result, "application-imports-domain-only:"))
}

func TestRunLintFile_AllTheMessagesOfAViolationAreListedAndThoseOfTheFileComeFirst(t *testing.T) {
	first := `{"id":"layer:order:db","rule":"layer","source_pkg":"internal/order","target_pkg":"internal/db","message":"internal/order/a.go imports internal/db","status":"new"}`
	second := `{"id":"layer:order:db","rule":"layer","source_pkg":"internal/order","target_pkg":"internal/db","message":"internal/order/b.go imports internal/db","status":"new"}`
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 0, first, second)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/order/b.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "New architecture violations of its package (1):")
	assert.Equal(t, 1, strings.Count(result, "  layer: internal/order → internal/db"))
	assert.Contains(t, result, "internal/order/a.go imports internal/db")
	assert.Less(t, indexOf(result, "internal/order/b.go imports"), indexOf(result, "internal/order/a.go imports"))
}

func TestRunLintFile_ViolationsAlreadyAcceptedAreCounted(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 2)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No findings in internal/application/order/order.go")
	assert.Contains(t, result, "2 architecture violations of its target already accepted.")
}

func TestRunLintFile_OneViolationAlreadyAcceptedIsSingular(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 1, violationOfThePackage)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "1 architecture violation of its target already accepted.")
	assert.Contains(t, result, "New architecture violations of its package (1):")
}

func TestRunLintFile_NoViolationsAndNoFindingsStillSaysNoFindings(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 0, violationOfAnotherPackage)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Equal(t, "No findings in internal/application/order/order.go", result)
}

func TestRunLintFile_ABlankLineSeparatesTheViolationsFromWhatPrecedes(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+lintViolationsProject("core", true, 0, violationOfThePackage)+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No new findings in internal/application/order/order.go\n\nNew architecture violations")
}

func TestRunLintFile_NoFindingsIsNotSaidWhenNoAnalyzerLookedAtTheFile(t *testing.T) {
	document := `{"projects":[{"name":"core","target_file":"docs/notes.md","reported_tools":[],"nobody_looked":true,"findings":[],"notes":[{"code":"nobody_looked","text":"No analyzer of core looks at docs/notes.md: no finding is not a clean file."}]}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "docs/notes.md"})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "No analyzer of core looks at docs/notes.md: no finding is not a clean file.")
}

func TestRunLintFile_AFindingWithoutALineHasNoLineZero(t *testing.T) {
	document := `{"projects":[{"name":"core","target_file":"main.go","reported_tools":["golangci-lint"],"nobody_looked":false,"findings":[{"tool":"golangci-lint","rule_id":"gofmt","severity":"warning","file_path":"main.go","line":0,"message":"not formatted"}]}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.NotContains(t, result, "Line 0")
	assert.Contains(t, result, "[warning] not formatted (golangci-lint:gofmt)")
}

func TestRunLintFile_NoFindingsIsSaidWhenAnAnalyzerLooked(t *testing.T) {
	document := `{"projects":[{"name":"core","target_file":"main.go","reported_tools":["golangci-lint"],"nobody_looked":false,"findings":[]}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Equal(t, "No findings in main.go", result)
}

func TestRunLintFile_NoFindingsIsSaidWhenAProjectLookedEvenIfAnotherDidNot(t *testing.T) {
	document := `{"projects":[{"name":"core","target_file":"main.go","reported_tools":[],"nobody_looked":true,"findings":[]},{"name":"cli","target_file":"main.go","reported_tools":["golangci-lint"],"nobody_looked":false,"findings":[]}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Equal(t, "No findings in main.go", result)
}

func TestRunLintFile_ABaselineThatKnowsFindingsButNoArchitectureSaysWhichKindHasNoBaseline(t *testing.T) {
	project := `{"name":"core","delta":{"has_previous":true},"newness":{"findings_compared":true,"violations_compared":false,"new_violations":1},"notes":[{"code":"no_architecture_baseline","text":"No baseline of the architecture to compare with: every violation counts as new."}],"findings":[],"reported_tools":["golangci-lint"],"violations":[` + violationOfThePackage + `]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, `{"projects":[`+project+`]}`), LintFileInput{File: "internal/application/order/order.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No baseline of the architecture to compare with: every violation counts as new.")
	assert.NotContains(t, result, "every finding")
}

func TestRunLintFile_AFileWithFindingsAndNoBaselineOfFindingsStillSaysEveryFindingCountsAsNew(t *testing.T) {
	project := `{"name":"core","newness":{"findings_compared":false,"violations_compared":true},"notes":[{"code":"no_baseline","text":"No baseline to compare with: every finding counts as new."}],"findings":[{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":5,"message":"first","status":""}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, `{"projects":[`+project+`]}`), LintFileInput{File: "core/a.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No baseline to compare with: every finding counts as new.")
	assert.NotContains(t, result, "architecture")
}

const judgedLocally = `"judged_by":"local","gate_from":"gavel.yaml"`

const sentenceOfTheLocalGate = "Judged with the quality gate of gavel.yaml and the baseline in .gavel/baseline."

func TestEveryAnswerBuiltOnALintRunSaysWhatItWasJudgedAgainst(t *testing.T) {
	document := `{"projects":[{"name":"core",` + judgedLocally + `,"findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"core/a.go","line":1,"message":"x","fingerprint":"f1","status":"new"}],
		"newness":{"findings_compared":true,"violations_compared":true,"new_findings":1,"new_violations":1,"findings_comparison":"compared","violations_comparison":"compared"},
		"violations":[{"id":"v1","rule":"layers","source_pkg":"core","target_pkg":"x","message":"core imports x","status":"new"}],"notes":[]}]}`
	answers := map[string]func() (string, error){
		"lint file": func() (string, error) {
			return runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "core/a.go"})
		},
		"findings": func() (string, error) {
			return runFindings(context.Background(), fakeCLI(t, document), FindingsInput{})
		},
		"architecture": func() (string, error) {
			return runArch(context.Background(), fakeCLI(t, document), ArchInput{})
		},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			result, err := answer()

			require.NoError(t, err)
			assert.Contains(t, result, sentenceOfTheLocalGate+"\n")
		})
	}
}

func TestTheSentenceOfWhatItWasJudgedAgainstComesAfterTheNotesAndNamesTheProjectWhenTheyDiffer(t *testing.T) {
	document := `{"projects":[
		{"name":"core",` + judgedLocally + `,"findings":[],"notes":[{"code":"no_baseline","text":"No baseline to compare with: every finding counts as new."}]},
		{"name":"web","judged_by":"local","gate_from":"server","server_url":"https://gavel.example","findings":[],"notes":[]}]}`

	result, err := runFindings(context.Background(), fakeCLI(t, document), FindingsInput{})

	require.NoError(t, err)
	assert.Less(t, indexOf(result, "No baseline to compare with"), indexOf(result, "core: "+sentenceOfTheLocalGate))
	assert.Contains(t, result, "web: Judged with the quality gate and the baseline of https://gavel.example, the ones CI uses. Nothing was sent.")
}

func TestRunLintFile_NewFindingsOfOtherFilesOfTheSameTargetAreCountedAndNamed(t *testing.T) {
	project := `{"name":"core","target_file":"core/a.go","verdict":"fail","delta":{"has_previous":true},"newness":{"findings_compared":true,"violations_compared":true,"new_findings":3},"findings":[
		{"tool":"t","rule_id":"r","severity":"error","file_path":"core/a.go","line":1,"message":"mine","fingerprint":"f1","status":"new"},
		{"tool":"t","rule_id":"r","severity":"error","file_path":"core/b.go","line":2,"message":"other","fingerprint":"f2","status":"new"},
		{"tool":"t","rule_id":"r","severity":"error","file_path":"core/c.go","line":3,"message":"another","fingerprint":"f3","status":"new"},
		{"tool":"t","rule_id":"r","severity":"error","file_path":"core/d.go","line":4,"message":"accepted","fingerprint":"f4","status":"existing"}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, `{"projects":[`+project+`]}`), LintFileInput{File: "core/a.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "mine")
	assert.NotContains(t, result, "another")
	assert.Contains(t, result, "2 new findings in other files of the same target: core/b.go, core/c.go")
}

func TestRunLintFile_WhenTheFileHasNoFindingsTheOthersOfItsTargetAreStillSaid(t *testing.T) {
	project := `{"name":"core","target_file":"core/a.go","verdict":"fail","delta":{"has_previous":true},"newness":{"findings_compared":true,"violations_compared":true,"new_findings":1},"findings":[
		{"tool":"t","rule_id":"r","severity":"error","file_path":"core/b.go","line":2,"message":"other","fingerprint":"f2","status":"new"}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, `{"projects":[`+project+`]}`), LintFileInput{File: "core/a.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "1 new finding in other files of the same target: core/b.go")
}

func TestTheToolsThatLintSayWhichProjectsWereNotLookedAt(t *testing.T) {
	skipped := `"skipped":[{"name":"free","reason":"it has no analyzer to run"}]`
	cases := map[string]struct {
		document string
		answer   func(t *testing.T, document string) string
		wanted   string
	}{
		"findings": {
			`{"projects":[{"name":"core","verdict":"pass","findings":[]}],` + skipped + `}`,
			func(t *testing.T, document string) string {
				t.Helper()
				result, err := runFindings(context.Background(), fakeCLI(t, document), FindingsInput{})
				require.NoError(t, err)
				return result
			}, "No findings",
		},
		"arch": {
			`{"projects":[{"name":"core","verdict":"pass","violations":[]}],` + skipped + `}`,
			func(t *testing.T, document string) string {
				t.Helper()
				result, err := formatArchOutput([]byte(document), false)
				require.NoError(t, err)
				return result
			}, "## core",
		},
		"lint file": {
			`{"projects":[{"name":"core","verdict":"pass","target_file":"core/a.go","findings":[]}],` + skipped + `}`,
			func(t *testing.T, document string) string {
				t.Helper()
				result, err := runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "core/a.go"})
				require.NoError(t, err)
				return result
			}, "core/a.go",
		},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			got := each.answer(t, each.document)

			assert.Contains(t, got, "free (it has no analyzer to run)")
			assert.Less(t, strings.Index(got, "free"), strings.Index(got, each.wanted))
		})
	}
}

func TestWhenEveryProjectWasSkippedTheAnswerIsThatNothingWasLookedAt(t *testing.T) {
	document := `{"projects":[],"skipped":[{"name":"free","reason":"it has no analyzer to run"}]}`

	findings, err := runFindings(context.Background(), fakeCLI(t, document), FindingsInput{})
	require.NoError(t, err)
	arch, err := formatArchOutput([]byte(document), false)
	require.NoError(t, err)
	file, err := runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "core/a.go"})
	require.NoError(t, err)

	for _, got := range []string{findings, arch, file} {
		assert.Contains(t, got, "Nothing was looked at")
		assert.Contains(t, got, "free (it has no analyzer to run)")
		assert.NotContains(t, got, "No findings.")
		assert.NotContains(t, got, "No architecture violations found")
	}
}
