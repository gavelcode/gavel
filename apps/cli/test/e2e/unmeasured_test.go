//go:build e2e

package e2e_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type judgedNote struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type judgedRuling struct {
	Subtype string `json:"subtype"`
	State   string `json:"state"`
	Detail  string `json:"detail"`
}

type judgedProject struct {
	Name               string         `json:"name"`
	Verdict            string         `json:"verdict"`
	FindingsCount      *int           `json:"findings_count"`
	CoveragePercent    *float64       `json:"coverage_percent"`
	NobodyLooked       bool           `json:"nobody_looked"`
	AnalysisIncomplete bool           `json:"analysis_incomplete"`
	ReportedTools      []string       `json:"reported_tools"`
	Notes              []judgedNote   `json:"notes"`
	Rulings            []judgedRuling `json:"rulings"`
}

func (project judgedProject) noteCodes() []string {
	codes := make([]string, 0, len(project.Notes))
	for _, note := range project.Notes {
		codes = append(codes, note.Code)
	}
	return codes
}

func (project judgedProject) ruling(subtype string) judgedRuling {
	for _, ruling := range project.Rulings {
		if ruling.Subtype == subtype {
			return ruling
		}
	}
	return judgedRuling{}
}

func judgedProjects(t *testing.T, result gavelResult) map[string]judgedProject {
	t.Helper()
	var parsed struct {
		Projects []judgedProject `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &parsed), "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	byName := map[string]judgedProject{}
	for _, project := range parsed.Projects {
		byName[project.Name] = project
	}
	require.Len(t, byName, len(parsed.Projects))
	return byName
}

const doesNotCompile = "//broken:broken"

func TestJudge_ATargetThatDoesNotCompileFailsNamedWithItsFirstErrorAndTheOtherProjectsAreJudged(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "one-does-not-compile", declaration(
		projectGate("good", "//clean/...", "go: [golangci-lint, archtest]"),
		projectGate("bad", doesNotCompile, "go: [golangci-lint, archtest]"),
	))
	args := []string{"judge", "--config=" + config, "--commit=c1", "--branch=main", "--no-baseline-update"}

	asJSON := runGavelInDir(t, workspace, append(args, "--json")...)
	asText := runGavelInDir(t, workspace, append(args, "--summary")...)

	assert.Equal(t, 1, asJSON.ExitCode, "stderr: %s", asJSON.Stderr)
	projects := judgedProjects(t, asJSON)
	require.Len(t, projects, 2)
	good, bad := projects["good"], projects["bad"]
	assert.Equal(t, "pass", good.Verdict, "the project that builds is judged")
	require.NotNil(t, good.FindingsCount)
	assert.Equal(t, 0, *good.FindingsCount)
	assert.False(t, good.AnalysisIncomplete)
	assert.Equal(t, "fail", bad.Verdict)
	assert.True(t, bad.AnalysisIncomplete)
	assert.Equal(t, "failed", bad.ruling("tool_execution").State)
	assert.Equal(t, "failed", bad.ruling("tests").State)
	assert.Contains(t, bad.noteCodes(), "build_failed")
	var built string
	for _, note := range bad.Notes {
		if note.Code == "build_failed" {
			built = note.Text
		}
	}
	assert.Contains(t, built, doesNotCompile, "the target that did not build is named")
	assert.Contains(t, built, "broken/broken.go:3:14: syntax error", "with the first error of the compiler")

	assert.Equal(t, 1, asText.ExitCode, "stderr: %s", asText.Stderr)
	assert.Contains(t, asText.Stdout, "VERDICT: PASS")
	assert.Contains(t, asText.Stdout, "VERDICT: FAIL")
	assert.Contains(t, asText.Stdout, doesNotCompile)
	assert.Contains(t, asText.Stdout, "syntax error")
	assert.Contains(t, asText.Stdout, "this is not a pass")
}

func TestJudge_AProjectNobodyLooksAtIsNeverAPassForItsFindings(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "nobody-looks", declaration(
		projectGate("notools", "//internal/domain/product/...", "{}"),
		projectGate("archonly", "//internal/domain/order/...", "go: [archtest]"),
		projectGate("onlytests", "//clean/...", "{}"),
	))
	args := []string{"judge", "--config=" + config, "--commit=c1", "--branch=main", "--no-baseline-update"}

	asJSON := runGavelInDir(t, workspace, append(args, "--json")...)
	asText := runGavelInDir(t, workspace, args...)

	assert.Equal(t, 1, asJSON.ExitCode, "stderr: %s", asJSON.Stderr)
	projects := judgedProjects(t, asJSON)
	require.Len(t, projects, 3)
	notools, archonly, onlytests := projects["notools"], projects["archonly"], projects["onlytests"]
	assert.Equal(t, "fail", onlytests.Verdict, "a project judged by its tests alone has no analyzer that looked at its code")
	assert.True(t, onlytests.NobodyLooked)
	assert.Equal(t, "failed", onlytests.ruling("code_quality").State)
	assert.Equal(t, "fail", notools.Verdict)
	assert.Nil(t, notools.FindingsCount, "a project with no tool has no count of findings, not zero")
	assert.True(t, notools.NobodyLooked)
	assert.Empty(t, notools.ReportedTools)
	assert.Contains(t, notools.noteCodes(), "not_judged")
	assert.Equal(t, "fail", archonly.Verdict)
	assert.True(t, archonly.NobodyLooked)
	assert.Empty(t, archonly.ReportedTools)
	assert.Contains(t, archonly.noteCodes(), "nobody_looked")
	assert.Equal(t, "failed", archonly.ruling("code_quality").State)
	assert.Equal(t, "no code_quality evidence was submitted", archonly.ruling("code_quality").Detail)

	assert.Equal(t, 1, asText.ExitCode, "stderr: %s", asText.Stderr)
	assert.Contains(t, asText.Stdout, "No analyzer looked for findings in archonly: 0 findings does not mean that the code is clean.")
	assert.Contains(t, asText.Stdout, "code_quality: FAIL — no code_quality evidence was submitted")
}

func TestLint_AFileNobodyReadsIsNeverSaidToBeClean(t *testing.T) {
	workspace := usableWorkspace(t)
	config := declared(t, "nobody-reads", declaration(
		projectGate("notools", "//clean/...", "{}"),
		projectGate("archonly", "//internal/domain/product/...", "go: [archtest]"),
	))
	base := []string{"lint", "--config=" + config, "--commit=c1", "--branch=main", "--no-baseline-update"}

	cases := map[string]struct {
		args     []string
		exit     int
		stdout   string
		stderr   string
		nobody   bool
		hasMatch bool
	}{
		"a file no target builds": {
			args:   []string{"--project=archonly", "--target-file=docs/notes.txt"},
			exit:   1,
			stderr: "no Bazel target builds docs/notes.txt: Gavel does not analyse it, and neither does CI",
		},
		"a file that does not exist": {
			args:   []string{"--project=archonly", "--target-file=nothing.go"},
			exit:   1,
			stderr: "target file nothing.go does not exist in the workspace",
		},
		"a file of a project without tools": {
			args:   []string{"--project=notools", "--target-file=clean/clean.go"},
			exit:   1,
			stderr: "No analyzer of notools looks at clean/clean.go: no finding is not a clean file.",
		},
		"a file of a project whose tools do not look": {
			args:     []string{"--project=archonly", "--target-file=internal/domain/product/product.go"},
			exit:     0,
			stdout:   "No analyzer of archonly looks at internal/domain/product/product.go: no finding is not a clean file.",
			nobody:   true,
			hasMatch: true,
		},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			asText := runGavelInDir(t, workspace, append(append([]string{}, base...), scenario.args...)...)
			asJSON := runGavelInDir(t, workspace, append(append([]string{}, base...), append(scenario.args, "--json")...)...)

			assert.Equal(t, scenario.exit, asText.ExitCode, "stdout: %s\nstderr: %s", asText.Stdout, asText.Stderr)
			assert.Equal(t, scenario.exit, asJSON.ExitCode, "stdout: %s\nstderr: %s", asJSON.Stdout, asJSON.Stderr)
			assert.Contains(t, asText.Stderr, scenario.stderr)
			assert.Contains(t, asText.Stdout, scenario.stdout)
			assert.NotContains(t, asText.Stdout+asText.Stderr, "No findings in")
			if scenario.hasMatch {
				for _, project := range judgedProjects(t, asJSON) {
					assert.Equal(t, scenario.nobody, project.NobodyLooked)
					assert.Empty(t, project.ReportedTools)
				}
				return
			}
			assert.NotContains(t, asJSON.Stdout, `"verdict":"pass"`)
			assert.NotContains(t, asJSON.Stdout, `"verdict": "pass"`)
		})
	}
}
