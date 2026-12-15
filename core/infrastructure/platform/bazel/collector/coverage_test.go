package collector_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/application/casefile/collectevidence"
	"github.com/usegavel/gavel/core/infrastructure/platform/bazel/collector"
	"github.com/usegavel/gavel/core/infrastructure/platform/bazel/runner"
)

var _ collectevidence.CoverageCollector = (*collector.BazelCoverageCollector)(nil)

func TestBazelCoverageCollector_ReturnsCoverageData(t *testing.T) {
	lcov := []byte("SF:main.go\nDA:1,1\nend_of_record\n")
	runner := &fakeAnalysisRunner{coverageData: lcov}
	c := collector.NewBazelCoverageCollector(runner)

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, lcov, res.Data)
}

func TestBazelCoverageCollector_RunnerError(t *testing.T) {
	r := &fakeAnalysisRunner{err: fmt.Errorf("bazel coverage failed")}
	c := collector.NewBazelCoverageCollector(r)

	_, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "run coverage")
}

func TestBazelCoverageCollector_NilWhenNoCoverage(t *testing.T) {
	runner := &fakeAnalysisRunner{}
	c := collector.NewBazelCoverageCollector(runner)

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, nil)

	require.NoError(t, err)
	assert.Nil(t, res.Data)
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

			res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, nil)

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

		res, err := c.CollectCoverage(context.Background(), t.TempDir(), []string{"//pkg:lib"}, nil, nil)

		require.NoError(t, err)
		assert.Equal(t, want, res.Tests)
	}
}
