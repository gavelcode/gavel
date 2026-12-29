//go:build e2e

package e2e_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJudge_NarrowingThePatternAndWideningItAgainInventsNoChangeOfCoverage(t *testing.T) {
	workspace := usableWorkspace(t)
	wide := declared(t, "scope-wide", scopedDeclaration("//internal/..."))
	narrow := declared(t, "scope-narrow", scopedDeclaration("//internal/domain/order/..."))

	first, firstRun := judgedWith(t, workspace, wide, "w1")
	require.Equal(t, "pass", first.Verdict, "stdout: %s", firstRun.Stdout)
	require.NotNil(t, first.CoveragePercent)
	narrowed, _ := judgedWith(t, workspace, narrow, "n1")
	widened, widenedRun := judgedWith(t, workspace, wide, "w2")

	require.NotNil(t, narrowed.CoveragePercent)
	assert.NotEqual(t, *first.CoveragePercent, *narrowed.CoveragePercent, "the narrow run must measure other lines for this test to mean anything")
	require.NotNil(t, narrowed.Delta)
	assert.Nil(t, narrowed.Delta.CoverageDelta, "the baseline measured another scope: there is no change to say")
	require.NotNil(t, widened.CoveragePercent)
	assert.Equal(t, *first.CoveragePercent, *widened.CoveragePercent)
	assert.Equal(t, "pass", widened.Verdict, "the same code, judged again over the same pattern, passes\nstdout: %s", widenedRun.Stdout)
	require.NotNil(t, widened.Delta)
	if widened.Delta.CoverageDelta != nil {
		assert.Zero(t, *widened.Delta.CoverageDelta, "no change of coverage was made")
	}
	assert.Zero(t, widened.Delta.NewViolations, "no violation is new in the code that was already judged")
	assert.Zero(t, widened.Delta.NewCount)
}
