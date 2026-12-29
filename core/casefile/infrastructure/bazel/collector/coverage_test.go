package collector_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

var _ collectevidence.CoverageCollector = (*collector.BazelCoverageCollector)(nil)

func TestBazelCoverageCollector_ReturnsCoverageData(t *testing.T) {
	lcov := []byte("SF:main.go\nDA:1,1\nend_of_record\n")
	runner := &fakeAnalysisRunner{coverageData: lcov}
	c := collector.NewBazelCoverageCollector(runner)

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, lcov, res.Data)
}

func TestBazelCoverageCollector_RunnerError(t *testing.T) {
	r := &fakeAnalysisRunner{err: fmt.Errorf("bazel coverage failed")}
	c := collector.NewBazelCoverageCollector(r)

	_, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "run coverage")
}

func TestBazelCoverageCollector_NilWhenNoCoverage(t *testing.T) {
	runner := &fakeAnalysisRunner{}
	c := collector.NewBazelCoverageCollector(runner)

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Nil(t, res.Data)
}

func TestBazelCoverageCollector_CarriesTheReasonWhyCoverageCouldNotBeRead(t *testing.T) {
	c := collector.NewBazelCoverageCollector(&fakeAnalysisRunner{coverageWarn: fmt.Errorf("bazel coverage had partial failures: //pkg:lib did not build")})

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.CoverageWarningPartial, res.Warning)
	assert.Equal(t, "bazel coverage had partial failures: //pkg:lib did not build", res.Reason)
}

func TestBazelCoverageCollector_MapsTheCoverageWarningToItsKind(t *testing.T) {
	cases := map[string]struct {
		warning error
		want    collectevidence.CoverageWarning
	}{
		"tests failed":     {fmt.Errorf("x: %w", runner.ErrCoverageTestsFailed), collectevidence.CoverageWarningTestsFailed},
		"no tests":         {fmt.Errorf("x: %w", runner.ErrCoverageNoTests), collectevidence.CoverageWarningNoTests},
		"partial failures": {fmt.Errorf("bazel coverage had partial failures"), collectevidence.CoverageWarningPartial},
		"no warning":       {nil, collectevidence.CoverageWarningNone},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			c := collector.NewBazelCoverageCollector(&fakeAnalysisRunner{coverageWarn: scenario.warning})

			res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

			require.NoError(t, err)
			assert.Equal(t, scenario.want, res.Warning)
		})
	}
}

func TestBazelCoverageCollector_CarriesTheTestOutcome(t *testing.T) {
	cases := map[runner.TestOutcome]collectevidence.TestOutcome{
		runner.TestsFailed:     collectevidence.TestsFailed,
		runner.TestsPassed:     collectevidence.TestsPassed,
		runner.TestsNotRun:     collectevidence.TestsNotRun,
		runner.TestsIncomplete: collectevidence.TestsIncomplete,
	}
	for from, want := range cases {
		c := collector.NewBazelCoverageCollector(&fakeAnalysisRunner{tests: from})

		res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

		require.NoError(t, err)
		assert.Equal(t, want, res.Tests)
	}
}

func TestBazelCoverageCollector_CarriesTheTestsThatFailed(t *testing.T) {
	c := collector.NewBazelCoverageCollector(&fakeAnalysisRunner{tests: runner.TestsFailed, failedTests: []string{"//pkg:a_test", "//pkg:b_test"}})

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, []string{"//pkg:a_test", "//pkg:b_test"}, res.FailedTests)
}

func TestBazelCoverageCollector_HandsTheOptionsToTheRunner(t *testing.T) {
	analysisRunner := &fakeAnalysisRunner{}
	c := collector.NewBazelCoverageCollector(analysisRunner)
	options := collectevidence.CoverageOptions{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//pkg/..."}

	_, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, options)

	require.NoError(t, err)
	assert.Equal(t, "small,large", analysisRunner.config.TestSizeFilters)
	assert.Equal(t, "-slow", analysisRunner.config.TestTagFilters)
	assert.Equal(t, "//pkg/...", analysisRunner.config.InstrumentationFilter)
}

func TestBazelCoverageCollector_WithoutOptionsLeavesTheRunnerOnItsDefaults(t *testing.T) {
	analysisRunner := &fakeAnalysisRunner{}
	c := collector.NewBazelCoverageCollector(analysisRunner)

	_, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Empty(t, analysisRunner.config.TestSizeFilters)
	assert.Empty(t, analysisRunner.config.TestTagFilters)
	assert.Empty(t, analysisRunner.config.InstrumentationFilter)
}

func TestBazelCoverageCollector_WhenNoTestWasFoundItSaysTheKindAndLeavesTheReasonToTheApplication(t *testing.T) {
	c := collector.NewBazelCoverageCollector(&fakeAnalysisRunner{coverageWarn: fmt.Errorf("x: %w", runner.ErrCoverageNoTests)})

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{TestSizeFilters: "small,medium"})

	require.NoError(t, err)
	assert.Equal(t, collectevidence.CoverageWarningNoTests, res.Warning)
	assert.Empty(t, res.Reason)
}

func TestBazelCoverageCollector_CarriesTheBuildWarningOfTheRun(t *testing.T) {
	r := &fakeAnalysisRunner{buildWarning: fmt.Errorf("the build failed: //pkg:lib: pkg/lib.go:3:14: syntax error")}
	c := collector.NewBazelCoverageCollector(r)

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Equal(t, "the build failed: //pkg:lib: pkg/lib.go:3:14: syntax error", res.BuildWarning)
}
