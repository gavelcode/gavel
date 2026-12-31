package collectevidence_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

func TestResultReportsWhatItCouldNotMeasure(t *testing.T) {
	tests := []struct {
		name      string
		collected collectevidence.Result
		want      finalize.Reported
	}{
		{"tests run and passed", collectevidence.Result{Tests: collectevidence.TestsPassed}, finalize.Reported{Tests: "passed"}},
		{"tests failed so there is no coverage", collectevidence.Result{Tests: collectevidence.TestsFailed, NoCoverageData: true, CoverageWarning: collectevidence.CoverageWarningTestsFailed}, finalize.Reported{Tests: "failed", CoverageGap: "tests_failed"}},
		{"the tests that failed are named", collectevidence.Result{Tests: collectevidence.TestsFailed, FailedTests: []string{"//a:x_test"}}, finalize.Reported{Tests: "failed", FailedTests: []string{"//a:x_test"}}},
		{"tests incomplete", collectevidence.Result{Tests: collectevidence.TestsIncomplete}, finalize.Reported{Tests: "incomplete"}},
		{"no tests were found", collectevidence.Result{Tests: collectevidence.TestsNotRun, NoCoverageData: true, CoverageWarning: collectevidence.CoverageWarningNoTests}, finalize.Reported{Tests: "not_run", CoverageGap: "no_tests"}},
		{"no coverage data", collectevidence.Result{Tests: collectevidence.TestsPassed, NoCoverageData: true}, finalize.Reported{Tests: "passed", CoverageGap: "no_data"}},
		{"new code could not be determined", collectevidence.Result{Tests: collectevidence.TestsPassed, NewCodeUnmeasured: true}, finalize.Reported{Tests: "passed", NewCodeGap: true}},
		{"nothing run at all", collectevidence.Result{}, finalize.Reported{Tests: "not_run"}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.collected.Reported())
		})
	}
}

func TestReportedCarriesWhatTheRunDidNotLookAt(t *testing.T) {
	left := []finalize.NotLookedAt{{Source: "golangci-lint", Place: "a/b.go"}}

	for _, noCoverage := range []bool{false, true} {
		got := collectevidence.Result{NotLookedAt: left, NoCoverageData: noCoverage}.Reported()

		assert.Equal(t, left, got.NotLookedAt)
	}
}
