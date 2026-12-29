package mcp_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
)

const ghostReason = "no target matches //ghost/...: check the pattern of the project in gavel.yaml"

func oneJudgedOneNot() []judgeworkspace.ProjectResult {
	four := 100.0
	return []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass", CommitSHA: "c0ffee", JudgedBy: judgeworkspace.JudgedByLocal, GateFrom: "gavel.yaml", CoveragePercent: four, ReportedTools: []string{"golangci-lint"}},
		{Name: "ghost", Verdict: "fail", CommitSHA: "c0ffee", NotJudged: ghostReason},
	}
}

func onlyNotJudged() []judgeworkspace.ProjectResult {
	return []judgeworkspace.ProjectResult{{Name: "ghost", Verdict: "fail", CommitSHA: "c0ffee", NotJudged: ghostReason}}
}

func answeringFor(t *testing.T, projects []judgeworkspace.ProjectResult) func(tool string, arguments map[string]any) string {
	t.Helper()
	var document bytes.Buffer
	require.NoError(t, outputjson.Write(&document, projects, nil))
	session := answering(t, document.String())
	return func(tool string, arguments map[string]any) string { return said(t, session, tool, arguments) }
}

func TestJudge_AProjectThatWasNotJudgedIsNamedAndNothingIsSaidOfItsGateOrFigures(t *testing.T) {
	ask := answeringFor(t, onlyNotJudged())

	got := ask("gavel_judge", nil)

	assert.Contains(t, got, "## ghost — NOT JUDGED")
	assert.Contains(t, got, ghostReason)
	for _, speech := range []string{"Judged with", "Judged without", "Findings:", "Coverage:", "Rulings", "rules marked FAIL", "Quality gate FAILED"} {
		assert.NotContains(t, got, speech)
	}
	assert.Contains(t, got, "ghost was not judged")
	assert.Contains(t, got, "solve that first")
}

func TestJudge_TheOthersAreJudgedAsAlwaysAndTheAdviceNamesTheOneThatWasNot(t *testing.T) {
	ask := answeringFor(t, oneJudgedOneNot())

	got := ask("gavel_judge", nil)

	assert.Contains(t, got, "## core — PASS")
	assert.Contains(t, got, "## ghost — NOT JUDGED")
	assert.Contains(t, got, "ghost was not judged")
	assert.NotContains(t, got, "rules marked FAIL")
}

func TestTheOtherToolsDoNotSpeakOfAProjectThatWasNotJudgedAsIfItWas(t *testing.T) {
	cases := map[string]struct {
		tool      string
		arguments map[string]any
		forbidden []string
	}{
		"arch":          {"gavel_arch", nil, []string{"has no architecture rule", "No architecture violations found", "was not evaluated"}},
		"coverage":      {"gavel_coverage", nil, []string{"typo", "Coverage: not measured"}},
		"coverage diff": {"gavel_coverage", map[string]any{"diff": true}, []string{"typo", "Coverage: not measured", "No previous baseline"}},
		"findings":      {"gavel_findings", nil, []string{"No findings."}},
		"lint file":     {"gavel_lint_file", map[string]any{"file": "a.go"}, []string{"No findings in"}},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			got := answeringFor(t, onlyNotJudged())(each.tool, each.arguments)

			assert.Contains(t, got, ghostReason)
			for _, speech := range each.forbidden {
				assert.NotContains(t, got, speech)
			}
		})
	}
}

func TestTheFindingsOfTheProjectsThatWereJudgedSaySoWhenAnotherWasNot(t *testing.T) {
	got := answeringFor(t, oneJudgedOneNot())("gavel_findings", nil)

	assert.Contains(t, got, ghostReason)
	assert.Contains(t, got, "No findings in core")
	assert.NotContains(t, got, "No findings.")
}

func TestTheArchitectureOfTheProjectsThatWereJudgedSaySoWhenAnotherWasNot(t *testing.T) {
	got := answeringFor(t, oneJudgedOneNot())("gavel_arch", nil)

	assert.Contains(t, got, ghostReason)
	assert.NotContains(t, got, "ghost —")
	assert.NotContains(t, got, "No architecture violations found.")
}
