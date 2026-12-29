package mcp

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunFindings_FlattensAllProjects(t *testing.T) {
	findingsJSON := `{"projects":[
		{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"core/a.go","line":5,"message":"unchecked error","fingerprint":"fp1"}]},
		{"name":"cli","findings":[{"tool":"golangci-lint","rule_id":"varnamelen","severity":"warning","file_path":"cli/b.go","line":10,"message":"name too short","fingerprint":"fp2"}]}
	]}`
	cli := fakeCLI(t, findingsJSON)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "core/a.go")
	assert.Contains(t, result, "cli/b.go")
	assert.Contains(t, result, "# Findings (2)")
}

func TestRunFindings_ByRuleSummary(t *testing.T) {
	findingsJSON := `{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"varnamelen","severity":"warning","file_path":"a.go","line":1,"message":"x","fingerprint":"f1"},
		{"tool":"golangci-lint","rule_id":"varnamelen","severity":"warning","file_path":"b.go","line":2,"message":"y","fingerprint":"f2"},
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"c.go","line":3,"message":"z","fingerprint":"f3"}
	]}]}`
	cli := fakeCLI(t, findingsJSON)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "By rule:")
	assert.Contains(t, result, "2 varnamelen")
	assert.Contains(t, result, "1 errcheck")
}

func TestRunFindings_RuleFilter(t *testing.T) {
	findingsJSON := `{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"varnamelen","severity":"warning","file_path":"a.go","line":1,"message":"short name","fingerprint":"f1"},
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"b.go","line":2,"message":"unchecked","fingerprint":"f2"}
	]}]}`
	cli := fakeCLI(t, findingsJSON)

	result, err := runFindings(context.Background(), cli, FindingsInput{Rule: "varnamelen"})

	require.NoError(t, err)
	assert.Contains(t, result, "a.go")
	assert.NotContains(t, result, "b.go")
	assert.Contains(t, result, "# Findings (1)")
}

func TestRunFindings_SeverityFilter(t *testing.T) {
	findingsJSON := `{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"varnamelen","severity":"warning","file_path":"a.go","line":1,"message":"short name","fingerprint":"f1"},
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"b.go","line":2,"message":"unchecked","fingerprint":"f2"}
	]}]}`
	cli := fakeCLI(t, findingsJSON)

	result, err := runFindings(context.Background(), cli, FindingsInput{Severity: "error"})

	require.NoError(t, err)
	assert.Contains(t, result, "b.go")
	assert.NotContains(t, result, "a.go")
}

func TestRunFindings_NewFindingsAreListedAndBaselinedOnesOnlyOnRequest(t *testing.T) {
	findingsJSON := `{"projects":[{"name":"core","delta":{"has_previous":true},"findings":[
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"aaa.go","line":1,"message":"baselined","fingerprint":"f1","status":"existing"},
		{"tool":"golangci-lint","rule_id":"varnamelen","severity":"warning","file_path":"zzz.go","line":99,"message":"brand new","fingerprint":"f2","status":"new"}
	]}]}`
	cli := fakeCLI(t, findingsJSON)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "zzz.go:99")
	assert.NotContains(t, result, "aaa.go")

	withAccepted, err := runFindings(context.Background(), cli, FindingsInput{IncludeAccepted: true})

	require.NoError(t, err)
	assert.Less(t, strings.Index(withAccepted, "zzz.go"), strings.Index(withAccepted, "aaa.go"))
}

func TestRunFindings_LimitTruncatesListButNotCounts(t *testing.T) {
	findingsJSON := `{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"a.go","line":1,"message":"one","fingerprint":"f1"},
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"b.go","line":2,"message":"two","fingerprint":"f2"},
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"c.go","line":3,"message":"three","fingerprint":"f3"}
	]}]}`
	cli := fakeCLI(t, findingsJSON)

	result, err := runFindings(context.Background(), cli, FindingsInput{Limit: 2})

	require.NoError(t, err)
	assert.Contains(t, result, "# Findings (3)")
	assert.Contains(t, result, "3 errcheck")
	assert.Contains(t, result, "Showing 2 of 3")
	assert.Contains(t, result, "counts above are complete")
	assert.Contains(t, result, "gavel_judge")
}

func TestRunFindings_NoFindings(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[{"name":"core","findings":[]}]}`)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No findings")
}

func TestRunFindings_NoFindingsIsNotSaidWhenNoAnalyzerReported(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[{"name":"core","nobody_looked":true,"findings":[],"notes":[{"code":"nobody_looked","text":"No analyzer looked for findings in core: 0 findings does not mean that the code is clean."}]}]}`)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "No analyzer looked for findings in core")
}

func TestRunFindings_NoFindingsIsSaidWhenSomeProjectWasAnalysed(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[{"name":"core","nobody_looked":true,"findings":[],"notes":[{"code":"nobody_looked","text":"No analyzer looked for findings in core: 0 findings does not mean that the code is clean."}]},{"name":"cli","nobody_looked":false,"findings":[],"notes":[]}]}`)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No findings")
	assert.Contains(t, result, "No analyzer looked for findings in core")
}

func TestRunFindings_WithProjectFilter(t *testing.T) {
	findingsJSON := `{"projects":[{"name":"web","findings":[{"tool":"eslint","rule_id":"no-unused-vars","severity":"warning","file_path":"app.ts","line":5,"message":"unused","fingerprint":"f1"}]}]}`
	cli := fakeCLI(t, findingsJSON)

	result, err := runFindings(context.Background(), cli, FindingsInput{Project: "web"})

	require.NoError(t, err)
	assert.Contains(t, result, "app.ts")
}

func TestRunFindings_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := runFindings(context.Background(), cli, FindingsInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "execute gavel lint")
}

func TestRunFindings_ParseError(t *testing.T) {
	cli := fakeCLI(t, "not json")
	_, err := runFindings(context.Background(), cli, FindingsInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not json")
	assert.NotContains(t, err.Error(), "invalid character")
}

const twoFindings = `{"projects":[{"name":"core","findings":[
	{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"a.go","line":1,"message":"x","fingerprint":"f1"},
	{"tool":"golangci-lint","rule_id":"varnamelen","severity":"warning","file_path":"b.go","line":2,"message":"y","fingerprint":"f2"}
]}]}`

const sameFindingInTwoProjects = `{"projects":[
	{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"shared/a.go","line":1,"message":"x","fingerprint":"f1"},{"tool":"golangci-lint","rule_id":"govet","severity":"error","file_path":"core/b.go","line":2,"message":"y","fingerprint":"f2"}]},
	{"name":"web","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"shared/a.go","line":1,"message":"x","fingerprint":"f1"}]}]}`

func TestRunFindings_AFindingCoveredByTwoProjectsIsListedOnceAndSaysWhichProjects(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, sameFindingInTwoProjects), FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "# Findings (2)")
	assert.Equal(t, 1, strings.Count(result, "shared/a.go:1"), result)
	assert.Contains(t, result, "shared/a.go:1 [error] x (golangci-lint:errcheck) [in core, web]")
	assert.NotContains(t, result, "core/b.go:2 [error] y (golangci-lint:govet) [in")
}

func TestRunLintFile_AFindingCoveredByTwoProjectsIsListedOnce(t *testing.T) {
	document := `{"projects":[
	{"name":"core","target_file":"shared/a.go","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"shared/a.go","line":1,"message":"x","fingerprint":"f1"}]},
	{"name":"web","target_file":"shared/a.go","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"shared/a.go","line":1,"message":"x","fingerprint":"f1"}]}]}`

	result, err := runLintFile(context.Background(), fakeCLI(t, document), LintFileInput{File: "shared/a.go"})

	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(result, "Line 1:"), result)
	assert.Contains(t, result, "[in core, web]")
}

func TestRunFindings_ASeverityThatDoesNotExistIsRefusedBeforeTheCLIRuns(t *testing.T) {
	_, err := runFindings(context.Background(), failingCLI(t), FindingsInput{Severity: "critical"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "critical")
	assert.Contains(t, err.Error(), "error, warning, note")
	assert.NotContains(t, err.Error(), "execute gavel lint")
}

func TestRunFindings_ABlankSeverityIsNoFilter(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, twoFindings), FindingsInput{Severity: "  "})

	require.NoError(t, err)
	assert.Contains(t, result, "# Findings (2)")
}

func TestRunFindings_AFilterThatMatchesNothingSaysSoInsteadOfNoFindings(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, twoFindings), FindingsInput{Rule: "errchek"})

	require.NoError(t, err)
	assert.Equal(t, "No new finding matches rule \"errchek\" (0 already accepted; 2 new without the filter).", strings.TrimSpace(result))
}

func TestRunFindings_BothFiltersAreNamed(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, twoFindings), FindingsInput{Rule: "varnamelen", Severity: "error"})

	require.NoError(t, err)
	assert.Equal(t, "No new finding matches rule \"varnamelen\" and severity \"error\" (0 already accepted; 2 new without the filters).", strings.TrimSpace(result))
}

func TestRunFindings_OneFindingWithoutTheFilterIsCountedInTheSingular(t *testing.T) {
	one := `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"a.go","line":1,"message":"x","fingerprint":"f1"}]}]}`

	result, err := runFindings(context.Background(), fakeCLI(t, one), FindingsInput{Severity: "note"})

	require.NoError(t, err)
	assert.Equal(t, "No new finding matches severity \"note\" (0 already accepted; 1 new without the filter).", strings.TrimSpace(result))
}

func TestRunFindings_WithoutFindingsAFilterStillSaysNoFindings(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, `{"projects":[{"name":"core","findings":[]}]}`), FindingsInput{Rule: "errcheck"})

	require.NoError(t, err)
	assert.Equal(t, "No findings.", strings.TrimSpace(result))
}

func TestRunFindings_TheIncompleteNoticeStaysInFrontOfTheNoMatchAnswer(t *testing.T) {
	degraded := `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"a.go","line":1,"message":"x","fingerprint":"f1"}],"analysis_incomplete":true,"notes":[{"code":"tool_incomplete","text":"Analysis incomplete — golangci-lint analysed only part of the project: timed out after 300s; this is not a pass, and an absence of findings does not mean the code is clean."}]}]}`

	result, err := runFindings(context.Background(), fakeCLI(t, degraded), FindingsInput{Rule: "errchek"})

	require.NoError(t, err)
	assert.Less(t, indexOf(result, "Analysis incomplete"), indexOf(result, "No new finding matches"))
}

func TestFindingsInputTellsTheAcceptedSeverities(t *testing.T) {
	field, found := reflect.TypeOf(FindingsInput{}).FieldByName("Severity")

	require.True(t, found)
	assert.Contains(t, field.Tag.Get("jsonschema"), "error, warning, note")
}

func TestRunFindings_LimitAppliesToTheAcceptedOnesThatAreListed(t *testing.T) {
	var accepted []string
	for line := 1; line <= 5; line++ {
		accepted = append(accepted, fmt.Sprintf(`{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"old.go","line":%d,"message":"old","fingerprint":"o%d","status":"existing"}`, line, line))
	}
	document := `{"projects":[{"name":"core","newness":{"findings_compared":true,"accepted_findings":5},"findings":[` + strings.Join(accepted, ",") + `]}]}`

	result, err := runFindings(context.Background(), fakeCLI(t, document), FindingsInput{IncludeAccepted: true, Limit: 2})

	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(result, "[already accepted]"))
	assert.Contains(t, result, "Showing 2 of 5 already accepted")
	assert.Contains(t, result, "Already accepted (5)")
}

func TestRunFindings_APlaceWithoutALineIsOnlyThePath(t *testing.T) {
	findingsJSON := `{"projects":[{"name":"core","delta":{"has_previous":true},"findings":[
		{"tool":"golangci-lint","rule_id":"missingdoc","severity":"warning","file_path":"whole.go","line":0,"message":"whole file","fingerprint":"f1","status":"new"},
		{"tool":"golangci-lint","rule_id":"old","severity":"warning","file_path":"kept.go","line":0,"message":"old whole file","fingerprint":"f2","status":"existing"}
	]}]}`

	result, err := runFindings(context.Background(), fakeCLI(t, findingsJSON), FindingsInput{IncludeAccepted: true})

	require.NoError(t, err)
	assert.Contains(t, result, "  whole.go [warning] whole file")
	assert.Contains(t, result, "  kept.go [warning] old whole file")
	assert.NotContains(t, result, ".go:0")
}

const acceptedOnlyIncompleteProject = `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"a.go","line":1,"message":"x","fingerprint":"f1","status":"existing"}],"newness":{"findings_compared":true,"accepted_findings":1},"analysis_incomplete":true,"notes":[{"code":"tool_incomplete","text":"Analysis incomplete — golangci-lint analysed only part of the project: timed out after 300s; this is not a pass, and an absence of findings does not mean the code is clean."}]}]}`

func TestRunFindings_NoNewFindingsOfAnIncompleteAnalysisSaysItIsOfThePartThatRan(t *testing.T) {
	result, err := runFindings(context.Background(), fakeCLI(t, acceptedOnlyIncompleteProject), FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "No new findings (1 already accepted) by the part of the analysis that ran.")
}

func TestRunLintFile_NoNewFindingsOfAnIncompleteAnalysisSaysItIsOfThePartThatRan(t *testing.T) {
	result, err := runLintFile(context.Background(), fakeCLI(t, acceptedOnlyIncompleteProject), LintFileInput{File: "a.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No new findings in a.go (1 already accepted) by the part of the analysis that ran")
}

func TestRunFindings_ARuleIsTakenAsTheAnswersPrintItWithItsToolOrWithoutIt(t *testing.T) {
	document := `{"projects":[{"name":"core","findings":[
		{"tool":"ruff","rule_id":"F401","severity":"error","file_path":"a.py","line":1,"message":"unused","fingerprint":"f1","status":"new"},
		{"tool":"golangci-lint","rule_id":"F401","severity":"error","file_path":"b.go","line":1,"message":"other tool","fingerprint":"f2","status":"new"}]}]}`
	cases := map[string]struct {
		rule  string
		wantA bool
		wantB bool
	}{
		"bare":       {"F401", true, true},
		"with tool":  {"ruff:F401", true, false},
		"other tool": {"golangci-lint:F401", false, true},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := runFindings(context.Background(), fakeCLI(t, document), FindingsInput{Rule: each.rule})

			require.NoError(t, err)
			assert.Equal(t, each.wantA, strings.Contains(result, "a.py"))
			assert.Equal(t, each.wantB, strings.Contains(result, "b.go"))
		})
	}
}
