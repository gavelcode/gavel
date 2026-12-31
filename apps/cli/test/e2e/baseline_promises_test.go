//go:build e2e

package e2e_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/internal/e2ebazel"
)

const (
	sourceWithTwoWarnings   = cleanPackageSource + "\nconst K0 = 0\nconst K1 = 1\n"
	sourceWithThreeWarnings = cleanPackageSource + "\nconst K0 = 0\nconst K1 = 1\nconst K2 = 2\n"
	sourceWithUncoveredCode = cleanPackageSource + "\n// Sub returns a minus b.\nfunc Sub(a, b int) int {\n\tc := a - b\n\treturn c\n}\n"
	sourceWithOneErrorLower = `// Package clean has one unchecked error.
package clean

import "os"




// Add removes a file and returns the sum of a and b.
func Add(a, b int) int {
	os.Remove("x")
	return a + b
}
`
	testThatFails = `package clean

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) == 3 {
		t.Fatal("this test fails on purpose")
	}
}
`

	warningsUpToFive = `        findings:
            max_error: 0
            max_warning: 5
`
	warningsUpToTwo = `        findings:
            max_error: 0
            max_warning: 2
`
	warningsUpToOne = `        findings:
            max_error: 100000
            max_warning: 1
`
	coverageMustNotFall = openFindingsGate + `        coverage:
            min: 0
            min_delta: 0.0
`
	baselineMergeConflict = "<<<<<<< HEAD\nabc\tgolangci-lint\tclean/clean.go\n=======\ndef\tgolangci-lint\tclean/clean.go\n>>>>>>> feat\n"
)

type baselinePromiseFinding struct {
	Severity    string `json:"severity"`
	Status      string `json:"status"`
	FilePath    string `json:"file_path"`
	Line        int    `json:"line"`
	Fingerprint string `json:"fingerprint"`
}

type baselinePromiseDelta struct {
	NewCount            int      `json:"new_count"`
	FixedCount          *int     `json:"fixed_count"`
	FixedUnknownBecause string   `json:"fixed_unknown_because"`
	ExistingCount       int      `json:"existing_count"`
	CoverageDelta       *float64 `json:"coverage_delta"`
	CoverageNotCompared string   `json:"coverage_not_compared"`
	FixedViolations     int      `json:"fixed_violations_count"`
}

type baselinePromiseNewness struct {
	FindingsComparison   string `json:"findings_comparison"`
	NewFindings          int    `json:"new_findings"`
	AcceptedFindings     int    `json:"accepted_findings"`
	ViolationsComparison string `json:"violations_comparison"`
	NewViolations        int    `json:"new_violations"`
	AcceptedViolations   int    `json:"accepted_violations"`
}

type baselinePromiseNote struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type baselinePromiseProject struct {
	Verdict            string                   `json:"verdict"`
	JudgedBy           string                   `json:"judged_by"`
	CoveragePercent    *float64                 `json:"coverage_percent"`
	Findings           []baselinePromiseFinding `json:"findings"`
	Delta              *baselinePromiseDelta    `json:"delta"`
	Newness            *baselinePromiseNewness  `json:"newness"`
	Notes              []baselinePromiseNote    `json:"notes"`
	Rulings            []lintPromiseRuling      `json:"rulings"`
	AnalysisIncomplete bool                     `json:"analysis_incomplete"`
}

func (project baselinePromiseProject) noteCodes() []string {
	var codes []string
	for _, note := range project.Notes {
		codes = append(codes, note.Code)
	}
	return codes
}

func (project baselinePromiseProject) ruling(subtype string) lintPromiseRuling {
	return lintPromiseProject{Rulings: project.Rulings}.ruling(subtype)
}

func (project baselinePromiseProject) countWithStatus(status string) int {
	count := 0
	for _, finding := range project.Findings {
		if finding.Status == status {
			count++
		}
	}
	return count
}

func baselineConfig(t *testing.T, name, project, gate string) string {
	t.Helper()
	return declared(t, name, declaration(gatedProject(project, "//clean/...", goTools, gate)))
}

func baselineJudgeWith(t *testing.T, workspace, config string, flags ...string) gavelResult {
	t.Helper()
	args := append([]string{"judge", "--config=" + config, "--commit=c1", "--branch=main"}, flags...)
	return runGavelInDir(t, workspace, args...)
}

func baselineJudgeAnswer(t *testing.T, workspace, config string, flags ...string) (baselinePromiseProject, gavelResult) {
	t.Helper()
	result := baselineJudgeWith(t, workspace, config, append(flags, "--json")...)
	var answer struct {
		Projects []baselinePromiseProject `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &answer), "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	require.Len(t, answer.Projects, 1)
	return answer.Projects[0], result
}

func baselineSavedBy(t *testing.T, workspace, config, project string, source string) map[string]string {
	t.Helper()
	changedFile(t, workspace, "clean/clean.go", source)
	result := baselineJudgeWith(t, workspace, config)
	require.Equal(t, 0, result.ExitCode, "the run that saves the baseline passes\nstdout: %s\nstderr: %s", result.Stdout, result.Stderr)
	saved := baselineFilesOf(t, workspace, project)
	require.Contains(t, saved, "findings")
	require.Contains(t, saved, "coverage")
	return saved
}

func acceptedFindings(t *testing.T, workspace, project string) []string {
	t.Helper()
	return fingerprintsIn(baselineFilesOf(t, workspace, project)["findings"])
}

func TestBaselinePromises(t *testing.T) {
	t.Run("baseline-01 a run that fails adds no new finding to the baseline, however many times it runs", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict := baselineConfig(t, "baseline01", "baseline01", strictFindingsGate)
		accepted := baselineSavedBy(t, workspace, strict, "baseline01", cleanPackageSource)
		require.Empty(t, fingerprintsIn(accepted["findings"]))
		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)

		for _, attempt := range []string{"first", "second"} {
			project, result := baselineJudgeAnswer(t, workspace, strict)

			assert.Equal(t, 1, result.ExitCode, attempt)
			assert.Equal(t, "fail", project.Verdict, attempt)
			require.NotNil(t, project.Delta, attempt)
			assert.Equal(t, 1, project.Delta.NewCount, attempt)
			assert.Equal(t, 1, project.countWithStatus("new"), attempt)
			assert.Equal(t, accepted, baselineFilesOf(t, workspace, "baseline01"), attempt)
		}
	})

	t.Run("baseline-02 a run that passes on the default branch accepts the new findings that were within the limit", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := baselineConfig(t, "baseline02", "baseline02", warningsUpToFive)
		baselineSavedBy(t, workspace, config, "baseline02", cleanPackageSource)
		changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)

		first, firstRun := baselineJudgeAnswer(t, workspace, config)
		afterFirst := acceptedFindings(t, workspace, "baseline02")
		second, secondRun := baselineJudgeAnswer(t, workspace, config)

		assert.Equal(t, 0, firstRun.ExitCode, firstRun.Stdout)
		assert.Equal(t, "pass", first.Verdict)
		require.NotNil(t, first.Delta)
		assert.Equal(t, 2, first.Delta.NewCount)
		assert.Len(t, afterFirst, 2)
		assert.Equal(t, 0, secondRun.ExitCode)
		require.NotNil(t, second.Delta)
		assert.Equal(t, 0, second.Delta.NewCount)
		assert.Equal(t, 2, second.Delta.ExistingCount)
		assert.Equal(t, afterFirst, acceptedFindings(t, workspace, "baseline02"))
	})

	t.Run("a project that has no baseline yet", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict := baselineConfig(t, "baseline-first", "firstrun", strictFindingsGate)
		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		forgetting := func(t *testing.T) {
			writtenBaseline(t, workspace, "firstrun", nil)
		}

		t.Run("baseline-04 and baseline-05 without a baseline every finding is new and the answer says there was nothing to compare with", func(t *testing.T) {
			forgetting(t)

			project, result := baselineJudgeAnswer(t, workspace, strict, "--no-baseline-update")
			asText := baselineJudgeWith(t, workspace, strict, "--no-baseline-update")

			assert.Equal(t, 1, result.ExitCode)
			assert.Equal(t, "fail", project.Verdict)
			require.Len(t, project.Findings, 1)
			assert.Zero(t, project.countWithStatus("existing"))
			require.NotNil(t, project.Newness)
			assert.Equal(t, "no_baseline", project.Newness.FindingsComparison)
			assert.Equal(t, 1, project.Newness.NewFindings)
			assert.Zero(t, project.Newness.AcceptedFindings)
			assert.Contains(t, project.noteCodes(), "no_baseline")
			assert.Equal(t, 1, asText.ExitCode)
			assert.Contains(t, asText.Stdout, "No baseline to compare with: every finding counts as new.")
			assert.Contains(t, asText.Stdout, "1 error (max 0)")
			assert.Contains(t, asText.Stdout, "golangci-lint:errcheck  NEW")
			assert.Empty(t, baselineFilesOf(t, workspace, "firstrun"))
		})

		t.Run("baseline-29 the run says that a first baseline was saved only when it was saved", func(t *testing.T) {
			forgetting(t)

			notSaving := baselineJudgeWith(t, workspace, strict, "--no-baseline-update")
			require.Empty(t, baselineFilesOf(t, workspace, "firstrun"))
			saving := baselineJudgeWith(t, workspace, strict)

			assert.NotContains(t, notSaving.Stdout, "baseline saved")
			assert.Contains(t, saving.Stdout, "first run — baseline saved. Future runs will evaluate new findings only.")
			assert.Contains(t, baselineFilesOf(t, workspace, "firstrun"), "findings")
		})

		t.Run("baseline-03 the first run saves what it saw as accepted, also when the verdict is fail", func(t *testing.T) {
			forgetting(t)

			first, firstRun := baselineJudgeAnswer(t, workspace, strict)
			saved := baselineFilesOf(t, workspace, "firstrun")
			second, secondRun := baselineJudgeAnswer(t, workspace, strict)

			assert.Equal(t, 1, firstRun.ExitCode)
			assert.Equal(t, "fail", first.Verdict)
			assert.Len(t, fingerprintsIn(saved["findings"]), 1)
			assert.Equal(t, 0, secondRun.ExitCode, secondRun.Stdout)
			assert.Equal(t, "pass", second.Verdict)
			require.NotNil(t, second.Delta)
			assert.Zero(t, second.Delta.NewCount)
			assert.Equal(t, 1, second.Delta.ExistingCount)
			assert.Equal(t, "existing", second.Findings[0].Status)
		})
	})

	t.Run("baseline-06 baseline-07 and baseline-22 a run in which a target did not build leaves the baseline as it was, creates none, and does not say what was fixed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline06-open", "baseline06", openFindingsGate)
		strict := baselineConfig(t, "baseline06-strict", "baseline06", strictFindingsGate)
		accepted := baselineSavedBy(t, workspace, open, "baseline06", sourceWithOneError)
		require.Len(t, fingerprintsIn(accepted["findings"]), 1)

		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		fixed, _ := baselineJudgeAnswer(t, workspace, strict, "--no-baseline-update")
		require.NotNil(t, fixed.Delta)
		require.NotNil(t, fixed.Delta.FixedCount, "when it builds, what was fixed is known")
		require.Equal(t, 1, *fixed.Delta.FixedCount)

		changedFile(t, workspace, "clean/clean.go", sourceThatDoesNotCompile)
		broken, brokenRun := baselineJudgeAnswer(t, workspace, strict)
		asText := baselineJudgeWith(t, workspace, strict)

		assert.Equal(t, 1, brokenRun.ExitCode)
		assert.Equal(t, "fail", broken.Verdict)
		assert.Equal(t, accepted, baselineFilesOf(t, workspace, "baseline06"))
		require.NotNil(t, broken.Delta)
		assert.Nil(t, broken.Delta.FixedCount)
		assert.Equal(t, "the analysis is incomplete", broken.Delta.FixedUnknownBecause)
		assert.Contains(t, asText.Stdout, "what was fixed is not known")
		assert.NotContains(t, asText.Stdout, "0 fixed")

		writtenBaseline(t, workspace, "baseline06", nil)
		unbuilt := baselineJudgeWith(t, workspace, strict)
		assert.Equal(t, 1, unbuilt.ExitCode)
		assert.Empty(t, baselineFilesOf(t, workspace, "baseline06"), "the run saved no baseline")
		assert.NotContains(t, unbuilt.Stdout, "baseline saved")

		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		built := baselineJudgeWith(t, workspace, strict)
		assert.Equal(t, 0, built.ExitCode, built.Stdout)
		assert.Contains(t, built.Stdout, "first run — baseline saved")
		assert.Contains(t, baselineFilesOf(t, workspace, "baseline06"), "findings")
	})

	t.Run("baseline-10 a finding that was fixed and comes back counts as new", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline10-open", "baseline10", openFindingsGate)
		strict := baselineConfig(t, "baseline10-strict", "baseline10", strictFindingsGate)
		baselineSavedBy(t, workspace, open, "baseline10", sourceWithOneError)
		require.Len(t, acceptedFindings(t, workspace, "baseline10"), 1)

		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		fixed, fixedRun := baselineJudgeAnswer(t, workspace, strict)
		afterFix := acceptedFindings(t, workspace, "baseline10")
		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		back, backRun := baselineJudgeAnswer(t, workspace, strict)

		assert.Equal(t, 0, fixedRun.ExitCode, fixedRun.Stdout)
		require.NotNil(t, fixed.Delta.FixedCount)
		assert.Equal(t, 1, *fixed.Delta.FixedCount)
		assert.Empty(t, afterFix)
		assert.Equal(t, 1, backRun.ExitCode, backRun.Stdout)
		assert.Equal(t, "fail", back.Verdict)
		assert.Equal(t, 1, back.Delta.NewCount)
		assert.Equal(t, 1, back.countWithStatus("new"))
		assert.Empty(t, acceptedFindings(t, workspace, "baseline10"))
	})

	t.Run("baseline-11 a baseline file that cannot be read stops the run before anything is analysed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := baselineConfig(t, "baseline11", "baseline11", strictFindingsGate)
		saved := baselineSavedBy(t, workspace, config, "baseline11", cleanPackageSource)
		changedFile(t, workspace, "clean/clean.go", sourceThatDoesNotCompile)

		scenes := map[string]struct {
			file    string
			content string
			wanted  string
		}{
			"conflict marks in findings":   {"findings", baselineMergeConflict, "line 1 is a merge conflict marker"},
			"conflict marks in coverage":   {"coverage.json", "<<<<<<< HEAD\n{}\n=======\n{}\n>>>>>>> feat\n", ""},
			"a coverage.json that is junk": {"coverage.json", "{not json", ""},
		}
		for name, scene := range scenes {
			writtenBaseline(t, workspace, "baseline11", saved)
			path := filepath.Join(workspace, ".gavel", "baseline", "baseline11", scene.file)
			require.NoError(t, os.WriteFile(path, []byte(scene.content), 0o644))

			result := baselineJudgeWith(t, workspace, config)

			assert.Equal(t, 1, result.ExitCode, name)
			assert.Contains(t, result.Stderr, filepath.Join(".gavel", "baseline", "baseline11", scene.file), name)
			assert.Contains(t, result.Stderr, scene.wanted, name)
			assert.Empty(t, result.Stdout, "%s: nothing was analysed, so there is no verdict and no build error", name)
			assert.Equal(t, scene.content, baselineFilesOf(t, workspace, "baseline11")[scene.file], name)
		}
	})

	t.Run("baseline-12 a baseline without an architecture file says that the violations were not compared", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := baselineConfig(t, "baseline12", "baseline12", strictFindingsGate)
		saved := baselineSavedBy(t, workspace, config, "baseline12", cleanPackageSource)
		require.Contains(t, saved, "architecture")

		with, _ := baselineJudgeAnswer(t, workspace, config, "--no-baseline-update")
		require.NoError(t, os.Remove(filepath.Join(workspace, ".gavel", "baseline", "baseline12", "architecture")))
		without, result := baselineJudgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, result.ExitCode, result.Stdout)
		require.NotNil(t, with.Newness)
		assert.Equal(t, "compared", with.Newness.ViolationsComparison)
		assert.NotContains(t, with.noteCodes(), "no_architecture_baseline")
		require.NotNil(t, without.Newness)
		assert.Equal(t, "no_baseline", without.Newness.ViolationsComparison)
		assert.Equal(t, "compared", without.Newness.FindingsComparison)
		assert.Contains(t, without.noteCodes(), "no_architecture_baseline")
		assert.Zero(t, without.Delta.FixedViolations)
	})

	t.Run("baseline-13 without a server a run on a branch that is not the default one leaves the baseline as it was", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline13-open", "baseline13", openFindingsGate)
		gate := baselineConfig(t, "baseline13-gate", "baseline13", warningsUpToFive)
		accepted := baselineSavedBy(t, workspace, open, "baseline13", sourceWithOneError)
		changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)

		onBranch, branchRun := baselineJudgeAnswer(t, workspace, gate, "--branch=feat")
		afterBranch := baselineFilesOf(t, workspace, "baseline13")
		baselineJudgeWith(t, workspace, gate)

		assert.Equal(t, 0, branchRun.ExitCode, branchRun.Stdout)
		require.NotNil(t, onBranch.Delta)
		assert.Equal(t, 2, onBranch.Delta.NewCount, "the warnings were seen")
		require.NotNil(t, onBranch.Delta.FixedCount)
		assert.Equal(t, 1, *onBranch.Delta.FixedCount, "the fix was seen")
		assert.Equal(t, accepted, afterBranch)
		assert.NotEqual(t, accepted, baselineFilesOf(t, workspace, "baseline13"), "on the default branch the same run does change it")
	})

	t.Run("baseline-14 and baseline-28 a run with --absolute does not change the baseline and says that nothing was compared", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline14-open", "baseline14", openFindingsGate)
		gate := baselineConfig(t, "baseline14-gate", "baseline14", warningsUpToOne)
		accepted := baselineSavedBy(t, workspace, open, "baseline14", sourceWithOneError)

		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		passing := baselineJudgeWith(t, workspace, gate, "--absolute")
		afterPass := baselineFilesOf(t, workspace, "baseline14")
		changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)
		failing := baselineJudgeWith(t, workspace, gate, "--absolute")
		afterFail := baselineFilesOf(t, workspace, "baseline14")
		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		old, oldRun := baselineJudgeAnswer(t, workspace, open, "--absolute")
		oldAsText := baselineJudgeWith(t, workspace, open, "--absolute")

		assert.Equal(t, 0, passing.ExitCode, passing.Stdout)
		assert.Contains(t, passing.Stdout, "VERDICT: PASS")
		assert.Equal(t, accepted, afterPass)
		assert.Equal(t, 1, failing.ExitCode, failing.Stdout)
		assert.Contains(t, failing.Stdout, "VERDICT: FAIL")
		assert.Equal(t, accepted, afterFail)
		assert.Equal(t, 0, oldRun.ExitCode)
		require.Len(t, old.Findings, 1, "the finding the baseline accepts is in the run")
		assert.Empty(t, old.Findings[0].Status)
		assert.Zero(t, old.countWithStatus("new")+old.countWithStatus("existing"))
		assert.Contains(t, oldAsText.Stdout, "Not compared: absolute run, so nothing counts as new or accepted")
		assert.NotContains(t, oldAsText.Stdout, "0 new")
		assert.NotContains(t, oldAsText.Stdout, "NEW")
	})

	t.Run("baseline-15 a run with --no-baseline-update does not change the baseline", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline15-open", "baseline15", openFindingsGate)
		strict := baselineConfig(t, "baseline15-strict", "baseline15", strictFindingsGate)
		accepted := baselineSavedBy(t, workspace, open, "baseline15", sourceWithOneError)
		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)

		project, result := baselineJudgeAnswer(t, workspace, strict, "--no-baseline-update")
		afterNoUpdate := baselineFilesOf(t, workspace, "baseline15")
		baselineJudgeWith(t, workspace, strict)

		assert.Equal(t, 0, result.ExitCode, result.Stdout)
		require.NotNil(t, project.Delta.FixedCount)
		assert.Equal(t, 1, *project.Delta.FixedCount)
		assert.Equal(t, accepted, afterNoUpdate)
		assert.Empty(t, acceptedFindings(t, workspace, "baseline15"), "without the flag the same run takes the fixed finding out")
	})

	t.Run("baseline-16 a gavel lint that passes adds nothing to the baseline when the gate has a coverage rule", func(t *testing.T) {
		workspace := usableWorkspace(t)
		withCoverage := baselineConfig(t, "baseline16-coverage", "baseline16", warningsUpToFive+"        coverage:\n            min: 0\n")
		withoutCoverage := baselineConfig(t, "baseline16-plain", "baseline16", warningsUpToFive)
		baselineSavedBy(t, workspace, withCoverage, "baseline16", cleanPackageSource)
		before := baselineFilesOf(t, workspace, "baseline16")
		changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)

		result := lintWith(t, workspace, withCoverage)
		afterCoverage := baselineFilesOf(t, workspace, "baseline16")
		plain := lintWith(t, workspace, withoutCoverage)

		assert.Equal(t, 0, result.ExitCode, result.Stdout)
		assert.Contains(t, result.Stdout, "VERDICT: PASS")
		assert.Contains(t, result.Stdout, "K0")
		assert.Equal(t, before, afterCoverage)
		assert.Equal(t, 0, plain.ExitCode)
		assert.Equal(t, before, baselineFilesOf(t, workspace, "baseline16"), "without a coverage rule a passing lint accepts nothing new either (lint-04)")
	})

	t.Run("baseline-17 gavel lint --target-file does not change the baseline", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline17-open", "baseline17", openFindingsGate)
		strict := baselineConfig(t, "baseline17", "baseline17", strictFindingsGate)
		accepted := baselineSavedBy(t, workspace, open, "baseline17", sourceWithOneError)
		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)

		oneFile := lintWith(t, workspace, strict, "--target-file=clean/clean.go")
		afterOneFile := baselineFilesOf(t, workspace, "baseline17")
		wholeProject := lintWith(t, workspace, strict)

		assert.Equal(t, 0, oneFile.ExitCode, oneFile.Stderr)
		assert.Equal(t, accepted, afterOneFile)
		assert.Equal(t, 0, wholeProject.ExitCode)
		assert.Empty(t, acceptedFindings(t, workspace, "baseline17"), "a run over the whole project does take the fixed finding out")
	})

	t.Run("baseline-18 a run that could not measure coverage leaves the coverage of the baseline as it was", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := baselineConfig(t, "baseline18", "baseline18", openFindingsGate)
		saved := baselineSavedBy(t, workspace, config, "baseline18", cleanPackageSource)
		changedFile(t, workspace, "clean/clean.go", sourceWithUncoveredCode)

		changedFile(t, workspace, "clean/clean_test.go", testThatFails)
		failing, failingRun := baselineJudgeAnswer(t, workspace, config)
		afterFailing := baselineFilesOf(t, workspace, "baseline18")
		linting := lintWith(t, workspace, config)
		afterLinting := baselineFilesOf(t, workspace, "baseline18")
		changedFile(t, workspace, "clean/clean_test.go", cleanPackageTest)
		passing, passingRun := baselineJudgeAnswer(t, workspace, config)

		assert.Equal(t, 1, failingRun.ExitCode, failingRun.Stdout)
		assert.Equal(t, "fail", failing.Verdict)
		assert.Equal(t, "failed", failing.ruling("tests").State)
		assert.Nil(t, failing.CoveragePercent, "the coverage was not measured")
		assert.Equal(t, saved["coverage"], afterFailing["coverage"])
		assert.Equal(t, saved["coverage.json"], afterFailing["coverage.json"])
		assert.Equal(t, 0, linting.ExitCode, linting.Stdout)
		assert.Equal(t, saved["coverage"], afterLinting["coverage"], "a passing run that measures no coverage")
		assert.Equal(t, saved["coverage.json"], afterLinting["coverage.json"], "a passing run that measures no coverage")
		assert.Equal(t, 0, passingRun.ExitCode)
		require.NotNil(t, passing.CoveragePercent)
		assert.Less(t, *passing.CoveragePercent, 100.0)
		assert.NotEqual(t, saved["coverage.json"], baselineFilesOf(t, workspace, "baseline18")["coverage.json"], "when the tests pass the new coverage is saved")
	})

	t.Run("baseline-19 a run that fails does not lower the coverage of the baseline", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := baselineConfig(t, "baseline19", "baseline19", coverageMustNotFall)
		saved := baselineSavedBy(t, workspace, config, "baseline19", cleanPackageSource)
		changedFile(t, workspace, "clean/clean.go", sourceWithUncoveredCode)

		first, firstRun := baselineJudgeAnswer(t, workspace, config)
		second, secondRun := baselineJudgeAnswer(t, workspace, config)

		for name, run := range map[string]gavelResult{"first": firstRun, "second": secondRun} {
			assert.Equal(t, 1, run.ExitCode, name)
		}
		assert.Equal(t, "fail", first.Verdict)
		assert.Equal(t, "failed", first.ruling("coverage").State)
		require.NotNil(t, first.Delta.CoverageDelta)
		assert.Negative(t, *first.Delta.CoverageDelta)
		require.NotNil(t, second.Delta.CoverageDelta)
		assert.Equal(t, *first.Delta.CoverageDelta, *second.Delta.CoverageDelta, "the loss is measured against the same baseline both times")
		assert.Equal(t, saved, baselineFilesOf(t, workspace, "baseline19"))
	})

	t.Run("baseline-20 a new architecture violation is new even when the same two layers already have an accepted one", func(t *testing.T) {
		workspace := usableWorkspace(t)
		changedFile(t, workspace, ".gavel/architecture.yml", archLayers)
		archPackage(t, workspace, "infra", "x", "")
		archPackage(t, workspace, "infra", "y", "")
		archPackage(t, workspace, "domain", "a", "x")
		archPackage(t, workspace, "domain", "b", "")
		declaring := func(name, gate string) string {
			return declared(t, name, declaration(gatedProject("baseline20", "//arch/...", goTools, gate)))
		}
		accepting, strict := declaring("baseline20-accepting", violationsUpToFive), declaring("baseline20-strict", noViolations)
		seeding := baselineJudgeWith(t, workspace, accepting)
		require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
		accepted := baselineFilesOf(t, workspace, "baseline20")
		require.Len(t, strings.Split(strings.TrimSpace(accepted["architecture"]), "\n"), 1, "the baseline accepted the one violation: %v", accepted)

		unchanged, unchangedRun := baselineJudgeAnswer(t, workspace, strict, "--no-baseline-update")
		changedFile(t, workspace, "arch/domain/b/b.go", fmt.Sprintf(archPackageImporting, "b", "y"))
		changedFile(t, workspace, "arch/domain/b/BUILD.bazel", fmt.Sprintf(archDomainBuild, "b", "domain", `"//arch/infra/y"`))
		another, anotherRun := baselineJudgeAnswer(t, workspace, strict, "--no-baseline-update")

		assert.Equal(t, 0, unchangedRun.ExitCode, unchangedRun.Stdout)
		require.NotNil(t, unchanged.Newness)
		assert.Equal(t, 0, unchanged.Newness.NewViolations)
		assert.Equal(t, 1, unchanged.Newness.AcceptedViolations)
		assert.Equal(t, 1, anotherRun.ExitCode, anotherRun.Stdout)
		assert.Equal(t, "fail", another.Verdict)
		require.NotNil(t, another.Newness)
		assert.Equal(t, 1, another.Newness.NewViolations)
		assert.Equal(t, 1, another.Newness.AcceptedViolations)
	})

	t.Run("baseline-21 when one file of the baseline cannot be written none of them changes and the command says why", func(t *testing.T) {
		ways := map[string]func(t *testing.T, folder string) func(){
			"the folder cannot be written": func(t *testing.T, folder string) func() {
				require.NoError(t, os.Chmod(folder, 0o555))
				return func() { require.NoError(t, os.Chmod(folder, 0o755)) }
			},
		}
		if runtime.GOOS == "darwin" {
			for _, name := range []string{"findings", "coverage", "coverage.json"} {
				ways[name+" is locked"] = func(t *testing.T, folder string) func() {
					path := filepath.Join(folder, name)
					require.NoError(t, exec.Command("chflags", "uchg", path).Run())
					return func() { require.NoError(t, exec.Command("chflags", "nouchg", path).Run()) }
				}
			}
		}
		for name, lock := range ways {
			t.Run("baseline-21 "+name, func(t *testing.T) {
				workspace := usableWorkspace(t)
				open := baselineConfig(t, "baseline21", "baseline21", openFindingsGate)
				accepted := baselineSavedBy(t, workspace, open, "baseline21", sourceWithOneError)
				require.Len(t, fingerprintsIn(accepted["findings"]), 1)
				changedFile(t, workspace, "clean/clean.go", cleanPackageSource)

				unlock := sync.OnceFunc(lock(t, filepath.Join(workspace, ".gavel", "baseline", "baseline21")))
				t.Cleanup(unlock)
				refused := baselineJudgeWith(t, workspace, open)

				assert.Equal(t, 1, refused.ExitCode, refused.Stdout)
				assert.Contains(t, refused.Stderr, "its baseline was not recorded")
				assert.Contains(t, refused.Stderr, filepath.Join(".gavel", "baseline", "baseline21"))
				assert.Equal(t, accepted, baselineFilesOf(t, workspace, "baseline21"))

				unlock()
				written := baselineJudgeWith(t, workspace, open)

				assert.Equal(t, 0, written.ExitCode, "stdout: %s\nstderr: %s", written.Stdout, written.Stderr)
				after := baselineFilesOf(t, workspace, "baseline21")
				assert.Empty(t, fingerprintsIn(after["findings"]), "the same run takes the finding out when it can write")
				assert.Len(t, after, len(accepted), "nothing else is left in the folder: %v", after)
			})
		}
	})

	t.Run("baseline-31 once there is a baseline, a run accepts what a rule of the gate looked at and nothing else", func(t *testing.T) {
		gates := map[string]string{
			"no gate":                   "",
			"a gate with only coverage": "        coverage:\n            min: 0\n",
		}
		for name, gate := range gates {
			t.Run("baseline-31 "+name+" accepts no new finding, takes out what was fixed, and the first run saves", func(t *testing.T) {
				workspace := usableWorkspace(t)
				project := "baseline31-" + strings.ReplaceAll(name, " ", "")
				config := declared(t, project, declaration(judgeProject(project, "//clean/...", goTools, gate)))
				changedFile(t, workspace, "clean/clean.go", sourceWithOneError)

				first := baselineJudgeWith(t, workspace, config)
				saved := acceptedFindings(t, workspace, project)
				changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)
				second, secondRun := baselineJudgeAnswer(t, workspace, config)
				afterSecond := baselineFilesOf(t, workspace, project)
				third, thirdRun := baselineJudgeAnswer(t, workspace, config)

				assert.Equal(t, 0, first.ExitCode, "stdout: %s\nstderr: %s", first.Stdout, first.Stderr)
				assert.Len(t, saved, 1, "the first run saves what it saw")
				assert.Equal(t, 0, secondRun.ExitCode, secondRun.Stdout)
				assert.Equal(t, "pass", second.Verdict)
				require.NotNil(t, second.Delta)
				assert.Equal(t, 2, second.Delta.NewCount)
				require.NotNil(t, second.Delta.FixedCount)
				assert.Equal(t, 1, *second.Delta.FixedCount)
				assert.Empty(t, fingerprintsIn(afterSecond["findings"]), "the error that was fixed left and the two warnings were not accepted")
				assert.Equal(t, 0, thirdRun.ExitCode)
				require.NotNil(t, third.Delta)
				assert.Equal(t, 2, third.Delta.NewCount, "the next run still says that they are new")
				assert.Equal(t, 0, third.Delta.ExistingCount)
				assert.Equal(t, afterSecond, baselineFilesOf(t, workspace, project))
			})
		}

		t.Run("baseline-31 with no gate the note says that the new ones are not accepted", func(t *testing.T) {
			workspace := usableWorkspace(t)
			config := declared(t, "baseline31-note", declaration(judgeProject("baseline31note", "//clean/...", goTools, "")))
			changedFile(t, workspace, "clean/clean.go", cleanPackageSource)

			project, result := baselineJudgeAnswer(t, workspace, config)
			asText := baselineJudgeWith(t, workspace, config)

			assert.Equal(t, 0, result.ExitCode, result.Stdout)
			var text string
			for _, note := range project.Notes {
				if note.Code == "no_quality_gate" {
					text = note.Text
				}
			}
			assert.Contains(t, text, "No quality gate is set for base"+"line31note: nothing was demanded")
			assert.Contains(t, text, "no new finding is accepted")
			assert.Contains(t, asText.Stdout, "no new finding is accepted")
		})

		t.Run("baseline-31 a rule of findings and a rule of architecture each accept only their own", func(t *testing.T) {
			scene := func(t *testing.T) string {
				workspace := usableWorkspace(t)
				changedFile(t, workspace, ".gavel/architecture.yml", archLayers)
				archPackage(t, workspace, "infra", "x", "")
				archPackage(t, workspace, "infra", "y", "")
				archPackage(t, workspace, "domain", "a", "x")
				archPackage(t, workspace, "domain", "b", "")
				return workspace
			}
			changeToNewViolationAndTwoWarnings := func(t *testing.T, workspace string) {
				changedFile(t, workspace, "arch/domain/b/b.go", fmt.Sprintf(archPackageImporting, "b", "y")+"\nconst K0 = 0\nconst K1 = 1\n")
				changedFile(t, workspace, "arch/domain/b/BUILD.bazel", fmt.Sprintf(archDomainBuild, "b", "domain", `"//arch/infra/y"`))
			}
			violationLines := func(files map[string]string) int {
				lines := 0
				for _, line := range strings.Split(files["architecture"], "\n") {
					if strings.TrimSpace(line) != "" {
						lines++
					}
				}
				return lines
			}

			t.Run("baseline-31 a gate with only architecture_violations accepts the violation and not the findings", func(t *testing.T) {
				workspace := scene(t)
				config := declared(t, "baseline31-arch", declaration(gatedProject("baseline31arch", "//arch/...", goTools, "        architecture_violations:\n            max: 5\n")))
				seeding := baselineJudgeWith(t, workspace, config)
				require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
				require.Equal(t, 1, violationLines(baselineFilesOf(t, workspace, "baseline31arch")))
				changeToNewViolationAndTwoWarnings(t, workspace)

				project, result := baselineJudgeAnswer(t, workspace, config)
				after := baselineFilesOf(t, workspace, "baseline31arch")
				again, _ := baselineJudgeAnswer(t, workspace, config, "--no-baseline-update")

				assert.Equal(t, 0, result.ExitCode, result.Stdout)
				assert.Equal(t, "pass", project.Verdict)
				assert.Equal(t, 2, violationLines(after), "the new violation was limited by a rule and is accepted")
				assert.Empty(t, fingerprintsIn(after["findings"]), "no rule looked at the findings")
				require.NotNil(t, again.Delta)
				assert.Equal(t, 2, again.Delta.NewCount)
				require.NotNil(t, again.Newness)
				assert.Zero(t, again.Newness.NewViolations)
			})

			t.Run("baseline-31 a gate with only findings accepts the findings and not the violation, and a fixed violation leaves", func(t *testing.T) {
				workspace := scene(t)
				config := declared(t, "baseline31-findings", declaration(gatedProject("baseline31findings", "//arch/...", goTools, warningsUpToFive)))
				seeding := baselineJudgeWith(t, workspace, config)
				require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
				require.Equal(t, 1, violationLines(baselineFilesOf(t, workspace, "baseline31findings")))
				changeToNewViolationAndTwoWarnings(t, workspace)

				project, result := baselineJudgeAnswer(t, workspace, config)
				after := baselineFilesOf(t, workspace, "baseline31findings")
				again, _ := baselineJudgeAnswer(t, workspace, config, "--no-baseline-update")

				assert.Equal(t, 0, result.ExitCode, result.Stdout)
				assert.Equal(t, "pass", project.Verdict)
				assert.Len(t, fingerprintsIn(after["findings"]), 2, "the warnings within the limit are accepted")
				assert.Equal(t, 1, violationLines(after), "no rule looked at the violations: the new one is not accepted")
				require.NotNil(t, again.Newness)
				assert.Equal(t, 1, again.Newness.NewViolations)
				assert.Equal(t, 1, again.Newness.AcceptedViolations)

				changedFile(t, workspace, "arch/domain/a/a.go", fmt.Sprintf(archPackageWithoutImports, "a"))
				changedFile(t, workspace, "arch/domain/a/BUILD.bazel", fmt.Sprintf(archDomainBuild, "a", "domain", ""))
				_, fixedRun := baselineJudgeAnswer(t, workspace, config)
				assert.Equal(t, 0, fixedRun.ExitCode)
				assert.Equal(t, 0, violationLines(baselineFilesOf(t, workspace, "baseline31findings")), "the violation that was fixed left the baseline")
			})
		})
	})

	t.Run("baseline-26 a finding that was fixed leaves the baseline also when the verdict is fail", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline26-open", "baseline26", openFindingsGate)
		gate := baselineConfig(t, "baseline26-gate", "baseline26", warningsUpToTwo)
		accepted := baselineSavedBy(t, workspace, open, "baseline26", sourceWithOneError)
		require.Len(t, fingerprintsIn(accepted["findings"]), 1)
		changedFile(t, workspace, "clean/clean.go", sourceWithThreeWarnings)

		project, result := baselineJudgeAnswer(t, workspace, gate)

		assert.Equal(t, 1, result.ExitCode, result.Stdout)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, 3, project.Delta.NewCount)
		require.NotNil(t, project.Delta.FixedCount)
		assert.Equal(t, 1, *project.Delta.FixedCount)
		assert.Empty(t, acceptedFindings(t, workspace, "baseline26"))
	})

	t.Run("baseline-27 an accepted finding is still accepted when lines are added above it", func(t *testing.T) {
		workspace := usableWorkspace(t)
		open := baselineConfig(t, "baseline27-open", "baseline27", openFindingsGate)
		strict := baselineConfig(t, "baseline27-strict", "baseline27", strictFindingsGate)
		baselineSavedBy(t, workspace, open, "baseline27", sourceWithOneError)
		changedFile(t, workspace, "clean/clean.go", sourceWithOneErrorLower)

		project, result := baselineJudgeAnswer(t, workspace, strict, "--no-baseline-update")

		assert.Equal(t, 0, result.ExitCode, result.Stdout)
		assert.Zero(t, project.Delta.NewCount)
		assert.Equal(t, 1, project.Delta.ExistingCount)
		require.Len(t, project.Findings, 1)
		assert.Equal(t, "existing", project.Findings[0].Status)
		assert.Equal(t, 11, project.Findings[0].Line, "it moved three lines down")
	})

	t.Run("baseline-30 coverage measured over another exclude is not compared", func(t *testing.T) {
		workspace := usableWorkspace(t)
		createdFile(t, workspace, "clean/bad/BUILD.bazel", "load(\"@rules_go//go:def.bzl\", \"go_library\")\n\ngo_library(\n    name = \"bad\",\n    srcs = [\"bad.go\"],\n    importpath = \"github.com/example/go-repo/clean/bad\",\n    visibility = [\"//visibility:public\"],\n)\n")
		createdFile(t, workspace, "clean/bad/bad.go", "// Package bad has code that no test runs.\npackage bad\n\n// Twice returns twice a.\nfunc Twice(a int) int {\n\tb := a * 2\n\treturn b\n}\n")
		scoped := func(name, exclude string) string {
			return declared(t, name, declaration(`    - name: baseline30
      pattern: //clean/...
`+exclude+`      tooling:
        `+goTools+`
      quality_gate:
`+coverageMustNotFall))
		}
		whole := scoped("baseline30-whole", "")
		narrower := scoped("baseline30-narrower", "      exclude: [//clean/bad/...]\n")
		saved := baselineSavedBy(t, workspace, whole, "baseline30", cleanPackageSource)
		require.Less(t, coverageOf(t, saved), 100.0, "the package without tests lowers the coverage of the baseline")

		same, sameRun := baselineJudgeAnswer(t, workspace, whole, "--no-baseline-update")
		other, otherRun := baselineJudgeAnswer(t, workspace, narrower, "--no-baseline-update")

		assert.Equal(t, 0, sameRun.ExitCode, sameRun.Stdout)
		require.NotNil(t, same.Delta.CoverageDelta, "over the same scope the change is given")
		assert.Zero(t, *same.Delta.CoverageDelta)
		assert.Equal(t, 0, otherRun.ExitCode, otherRun.Stdout)
		require.NotNil(t, other.CoveragePercent)
		assert.Equal(t, 100.0, *other.CoveragePercent, "the narrower scope measures other lines")
		assert.Nil(t, other.Delta.CoverageDelta)
		assert.Equal(t, "the baseline measured another scope", other.Delta.CoverageNotCompared)
	})
}

const (
	archDomainBuild = `load("@rules_go//go:def.bzl", "go_library")

go_library(
    name = "%[1]s",
    srcs = ["%[1]s.go"],
    importpath = "github.com/example/go-repo/arch/%[2]s/%[1]s",
    visibility = ["//visibility:public"],
    deps = [%[3]s],
)
`
	archPackageWithoutImports = "// Package %[1]s has no imports.\npackage %[1]s\n\n// Value returns 1.\nfunc Value() int { return 1 }\n"
	archPackageImporting      = "// Package %[1]s imports %[2]s.\npackage %[1]s\n\nimport \"github.com/example/go-repo/arch/infra/%[2]s\"\n\n// Value returns the value of %[2]s.\nfunc Value() int { return %[2]s.Value() }\n"
	archLayers                = `layers:
  domain: ["arch/domain/..."]
  infrastructure: ["arch/infra/..."]

rules:
  - name: domain-imports-nothing
    source: domain
    deny: [infrastructure]
`
	violationsUpToFive = openFindingsGate + "        architecture_violations:\n            max: 5\n"
	noViolations       = openFindingsGate + "        architecture_violations:\n            max: 0\n"
)

func archPackage(t *testing.T, workspace, layer, name, imports string) {
	t.Helper()
	build, source := fmt.Sprintf(archDomainBuild, name, layer, ""), fmt.Sprintf(archPackageWithoutImports, name)
	if imports != "" {
		build = fmt.Sprintf(archDomainBuild, name, layer, `"//arch/infra/`+imports+`"`)
		source = fmt.Sprintf(archPackageImporting, name, imports)
	}
	relative := filepath.Join("arch", layer, name)
	createdFile(t, workspace, filepath.Join(relative, "BUILD.bazel"), build)
	createdFile(t, workspace, filepath.Join(relative, name+".go"), source)
}

func coverageOf(t *testing.T, baseline map[string]string) float64 {
	t.Helper()
	var parsed struct {
		Percent float64 `json:"percent"`
	}
	require.NoError(t, json.Unmarshal([]byte(baseline["coverage.json"]), &parsed))
	return parsed.Percent
}

func TestGateRulesOfConfigPromises(t *testing.T) {
	t.Run("config-06 a findings rule with nothing under it allows no new finding", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := baselineConfig(t, "config06", "config06", "        findings:\n")

		clean, cleanRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)
		warned, warnedRun := lintAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, cleanRun.ExitCode, cleanRun.Stdout)
		assert.Equal(t, "pass", onlyProject(t, clean).Verdict)
		assert.Equal(t, 1, warnedRun.ExitCode, warnedRun.Stdout)
		assert.Equal(t, "fail", onlyProject(t, warned).Verdict)
		assert.Equal(t, 2, onlyProject(t, warned).countOf("warning"))
		assert.Equal(t, "failed", onlyProject(t, warned).ruling("code_quality").State)
	})

	t.Run("config-07 when a findings rule writes the limit of one severity only the others allow none", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := baselineConfig(t, "config07", "config07", "        findings:\n            max_warning: 5\n")

		changedFile(t, workspace, "clean/clean.go", sourceWithTwoWarnings)
		warnings, warningsRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		changedFile(t, workspace, "clean/clean.go", sourceWithOneError)
		errored, erroredRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		asText := lintWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, warningsRun.ExitCode, warningsRun.Stdout)
		assert.Equal(t, "pass", onlyProject(t, warnings).Verdict)
		assert.Equal(t, 2, onlyProject(t, warnings).countOf("warning"))
		assert.Equal(t, 1, erroredRun.ExitCode, erroredRun.Stdout)
		assert.Equal(t, "fail", onlyProject(t, errored).Verdict)
		assert.Contains(t, asText.Stdout, "1 error (max 0)")
	})
}

const serverGateAcceptingErrors = `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":1000000,"max_warning":1000000,"max_note":1000000}}}]}`

type baselineGitRepository struct {
	workspace string
	day       int
}

func startedGitRepository(t *testing.T, workspace string) *baselineGitRepository {
	t.Helper()
	changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
	repository := &baselineGitRepository{workspace: workspace, day: 1}
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(filepath.Join(workspace, ".git"))) })
	repository.git(t, "init", "--quiet", "--initial-branch=main")
	return repository
}

func (repository *baselineGitRepository) git(t *testing.T, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = repository.workspace
	moment := fmt.Sprintf("2026-01-%02dT12:00:00+00:00", repository.day)
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=gavel", "GIT_AUTHOR_EMAIL=gavel@example.com",
		"GIT_COMMITTER_NAME=gavel", "GIT_COMMITTER_EMAIL=gavel@example.com",
		"GIT_AUTHOR_DATE="+moment, "GIT_COMMITTER_DATE="+moment)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), output)
	return strings.TrimSpace(string(output))
}

func (repository *baselineGitRepository) committed(t *testing.T, source string) string {
	t.Helper()
	repository.day++
	require.NoError(t, os.WriteFile(filepath.Join(repository.workspace, "clean", "clean.go"), []byte(source), 0o644))
	repository.git(t, "add", "clean/clean.go")
	repository.git(t, "commit", "--quiet", "--allow-empty", "--message", "change")
	return repository.git(t, "rev-parse", "HEAD")
}

func TestBaselinePromisesWithAServer(t *testing.T) {
	server := startLintServer(t)

	t.Run("baseline-23 with a server the run does not use the local baseline", func(t *testing.T) {
		workspace := usableWorkspace(t)
		server.hasProject(t, "baseline23", serverGateAcceptingErrors)
		config := baselineConfig(t, "baseline23", "baseline23", openFindingsGate)
		baselineSavedBy(t, workspace, config, "baseline23", cleanPackageSource)
		findings := filepath.Join(workspace, ".gavel", "baseline", "baseline23", "findings")
		require.NoError(t, os.WriteFile(findings, []byte(baselineMergeConflict), 0o644))

		withoutServer := baselineJudgeWith(t, workspace, config)
		project, withServer := baselineJudgeAnswer(t, workspace, config, server.flags()...)

		assert.Equal(t, 1, withoutServer.ExitCode)
		assert.Contains(t, withoutServer.Stderr, "line 1 is a merge conflict marker")
		assert.Equal(t, 0, withServer.ExitCode, "stdout: %s\nstderr: %s", withServer.Stdout, withServer.Stderr)
		assert.Equal(t, "pass", project.Verdict)
		assert.Equal(t, "server", project.JudgedBy)
		assert.Equal(t, baselineMergeConflict, string(mustRead(t, findings)))
	})

	t.Run("baseline-24 when the server cannot be reached the command fails instead of comparing with the local baseline", func(t *testing.T) {
		workspace := usableWorkspace(t)
		strict := baselineConfig(t, "baseline24", "baseline24", strictFindingsGate)
		accepted := baselineSavedBy(t, workspace, strict, "baseline24", cleanPackageSource)

		local := baselineJudgeWith(t, workspace, strict, "--no-baseline-update")
		dead := baselineJudgeWith(t, workspace, strict, "--server=http://"+freeAddress(t), "--token="+server.token)

		assert.Equal(t, 0, local.ExitCode, local.Stderr)
		assert.Contains(t, local.Stdout, "VERDICT: PASS")
		assert.Equal(t, 1, dead.ExitCode, "stdout: %s", dead.Stdout)
		assert.Contains(t, dead.Stderr, "the baseline on the server")
		assert.Contains(t, dead.Stderr, "connection refused")
		assert.NotContains(t, dead.Stdout, "VERDICT")
		assert.Equal(t, accepted, baselineFilesOf(t, workspace, "baseline24"))
	})

	t.Run("baseline-25 on a server judging an old commit again does not put back what a later commit fixed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		repository := startedGitRepository(t, workspace)
		keys := []string{"baseline25", "baseline25-without-fix"}
		for _, key := range keys {
			server.hasProject(t, key, serverGateAcceptingErrors)
		}
		config := func(key string) string {
			return baselineConfig(t, key, key, openFindingsGate)
		}
		judgedOn := func(key, commit string) (baselinePromiseProject, gavelResult) {
			return baselineJudgeAnswer(t, workspace, config(key), append(server.flags(), "--commit="+commit)...)
		}
		refusingErrors := func(key string) {
			status, body := serverCall(t, http.MethodPut, server.url+"/api/v1/projects/"+key+"/quality-gate", serverGateRefusingErrs, server.session, "")
			require.Equal(t, http.StatusNoContent, status, string(body))
		}

		withError := repository.committed(t, sourceWithOneError)
		for _, key := range keys {
			_, run := judgedOn(key, withError)
			require.Equal(t, 0, run.ExitCode, run.Stderr)
		}
		fixed := repository.committed(t, cleanPackageSource)
		afterFix, fixRun := judgedOn(keys[0], fixed)
		require.Equal(t, 0, fixRun.ExitCode, fixRun.Stderr)
		require.NotNil(t, afterFix.Delta.FixedCount)
		require.Equal(t, 1, *afterFix.Delta.FixedCount, "the later commit fixed the finding")
		require.NoError(t, os.WriteFile(filepath.Join(workspace, "clean", "clean.go"), []byte(sourceWithOneError), 0o644))
		_, again := judgedOn(keys[0], withError)
		require.Equal(t, 0, again.ExitCode, again.Stderr)

		for _, key := range keys {
			refusingErrors(key)
		}
		next := repository.committed(t, sourceWithOneError)
		afterOldCommit, oldRun := judgedOn(keys[0], next)
		withoutFix, withoutFixRun := judgedOn(keys[1], next)

		assert.Equal(t, 1, oldRun.ExitCode, "stdout: %s", oldRun.Stdout)
		assert.Equal(t, "fail", afterOldCommit.Verdict)
		require.NotNil(t, afterOldCommit.Delta)
		assert.Equal(t, 1, afterOldCommit.Delta.NewCount)
		assert.Zero(t, afterOldCommit.Delta.ExistingCount)
		assert.Equal(t, 0, withoutFixRun.ExitCode, "the same finding on a server that never saw it fixed is accepted: %s", withoutFixRun.Stdout)
		assert.Zero(t, withoutFix.Delta.NewCount)
		assert.Equal(t, 1, withoutFix.Delta.ExistingCount)
	})
}

const (
	pythonPackageBuild = `load("@rules_python//python:defs.bzl", "py_library")

py_library(
    name = "extra",
    srcs = [
        "a.py",
        "b.py",
    ],
    visibility = ["//visibility:public"],
)
`
	pythonWithUnusedImport = "\"\"\"Module a.\"\"\"\n\nimport os\n\n\ndef one():\n    \"\"\"Return one.\"\"\"\n    return 1\n"
	pythonWithoutIt        = "\"\"\"Module a.\"\"\"\n\n\ndef one():\n    \"\"\"Return one.\"\"\"\n    return 1\n"
	pythonSecondFile       = "\"\"\"Module b.\"\"\"\n\n\ndef two():\n    \"\"\"Return two.\"\"\"\n    return 2\n"
	pythonSyntaxError      = "def broken(:\n"
	pythonRuffGate         = `      pattern: //extra/...
      tooling:
        python: [ruff]
      quality_gate:
        findings:
            max_error: 100000
            max_warning: 100000
`
)

func pythonWorkspaceOf(t *testing.T) string {
	t.Helper()
	root := projectRoot(t)
	digest := sha256.Sum256([]byte(root))
	dir, err := e2ebazel.PrivateFolder("gavel-e2e-cli-python-" + hex.EncodeToString(digest[:6]))
	require.NoError(t, err)
	if _, statErr := os.Stat(dir); statErr == nil {
		require.NoError(t, bazelRuns.Expunge(dir, dir))
	}
	require.NoError(t, os.RemoveAll(dir))
	t.Cleanup(func() {
		require.NoError(t, bazelRuns.Expunge(dir, dir))
		require.NoError(t, os.RemoveAll(dir))
	})
	source := filepath.Join(root, "examples", "python-repo")
	require.NoError(t, filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return os.Mkdir(dir, 0o700)
		}
		if strings.HasPrefix(entry.Name(), "bazel-") || relative == filepath.Join(".gavel", "baseline") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		destination := filepath.Join(dir, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	}))
	require.NoError(t, diskCache.Use(dir))
	for relative, content := range map[string]string{
		"extra/BUILD.bazel": pythonPackageBuild,
		"extra/a.py":        pythonWithUnusedImport,
		"extra/b.py":        pythonSecondFile,
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, relative)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, relative), []byte(content), 0o644))
	}
	return dir
}

func TestBaselinePromisesOnPython(t *testing.T) {
	workspace := pythonWorkspaceOf(t)
	configDir := filepath.Join(workspace, ".gavel-e2e-configs")
	require.NoError(t, os.MkdirAll(configDir, 0o755))
	config := filepath.Join(configDir, "baseline08.yaml")
	require.NoError(t, os.WriteFile(config, []byte(declaration("    - name: baseline08\n"+pythonRuffGate)), 0o644))
	write := func(relative, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(workspace, relative), []byte(content), 0o644))
	}

	t.Run("baseline-08 a run in which a tool looked at only part of the project takes nothing out of the baseline", func(t *testing.T) {
		seeding := baselineJudgeWith(t, workspace, config)
		require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
		accepted := baselineFilesOf(t, workspace, "baseline08")
		require.Len(t, fingerprintsIn(accepted["findings"]), 1, "ruff's finding in a.py is accepted: %v", accepted)

		write("extra/a.py", pythonWithoutIt)
		write("extra/b.py", pythonSyntaxError)
		partial, partialRun := baselineJudgeAnswer(t, workspace, config)
		afterPartial := baselineFilesOf(t, workspace, "baseline08")

		assert.True(t, partial.AnalysisIncomplete, "stdout: %s", partialRun.Stdout)
		for _, line := range strings.Split(strings.TrimSpace(accepted["findings"]), "\n") {
			assert.Contains(t, afterPartial["findings"], line+"\n", "what the baseline accepted is still there")
		}

		write("extra/b.py", pythonSecondFile)
		complete, completeRun := baselineJudgeAnswer(t, workspace, config)

		assert.False(t, complete.AnalysisIncomplete, "stdout: %s", completeRun.Stdout)
		require.NotNil(t, complete.Delta)
		require.NotNil(t, complete.Delta.FixedCount)
		assert.Equal(t, 1, *complete.Delta.FixedCount, "the fix of a.py; the findings of the syntax error of b.py never entered the baseline")
		assert.Empty(t, fingerprintsIn(baselineFilesOf(t, workspace, "baseline08")["findings"]), "the same fix without the syntax error does take it out")
	})
}
