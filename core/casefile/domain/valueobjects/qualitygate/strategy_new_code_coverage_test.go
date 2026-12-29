package qualitygate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
)

func TestMinNewCodeCoverageShouldPassAboveThreshold(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)

	content, err := coverage.NewPatchContent(9, 10)
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.True(t, outcome.Passed())
}

func TestMinNewCodeCoverageShouldPassAtExactThreshold(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)

	content, err := coverage.NewPatchContent(8, 10)
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.True(t, outcome.Passed())
}

func TestMinNewCodeCoverageShouldFailBelowThreshold(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)

	content, err := coverage.NewPatchContent(7, 10)
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.False(t, outcome.Passed())
	assert.Contains(t, outcome.Detail(), "70.0%")
	assert.Contains(t, outcome.Detail(), "80.0%")
}

func TestMinNewCodeCoverageShouldPassWithZeroCoverableLines(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)

	content, err := coverage.NewPatchContent(0, 0)
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.True(t, outcome.Passed())
}

func TestMinNewCodeCoverageShouldRejectNegativeMin(t *testing.T) {
	_, err := qualitygate.NewMinNewCodeCoverage(-1)
	assert.Error(t, err)
}

func TestMinNewCodeCoverageShouldRejectMinAboveHundred(t *testing.T) {
	_, err := qualitygate.NewMinNewCodeCoverage(101)
	assert.Error(t, err)
}

func TestMinNewCodeCoverageNamesTheFilesThatWereNotMeasured(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	content, err := coverage.NewPatchContent(0, 202, coverage.NotMeasured("internal/domain/refund/refund.go"))
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.False(t, outcome.Passed())
	assert.Equal(t, "0.0% new code coverage (min 80.0%); not measured: internal/domain/refund/refund.go", outcome.Detail())
}

func TestMinNewCodeCoverageNamesAtMostThreeFilesAndCountsTheRest(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	content, err := coverage.NewPatchContent(0, 9, coverage.NotMeasured("e.go", "d.go", "c.go", "b.go", "a.go"))
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.Equal(t, "0.0% new code coverage (min 80.0%); not measured: a.go, b.go, c.go and 2 more", outcome.Detail())
}

func TestMinNewCodeCoverageFailsWhenOnlyUnmeasuredLinesChanged(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	content, err := coverage.NewPatchContent(0, 5, coverage.NotMeasured("a.go"))
	require.NoError(t, err)

	assert.False(t, strategy.Evaluate(content).Passed())
}

func TestMinNewCodeCoveragePassesWithNothingCoverableAndNothingUnmeasured(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	content, err := coverage.NewPatchContent(0, 0)
	require.NoError(t, err)

	assert.True(t, strategy.Evaluate(content).Passed())
}

func TestMinNewCodeCoverageNeverReadsAFailedMinimumAsReached(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	content, err := coverage.NewPatchContent(7996, 10000)
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.False(t, outcome.Passed())
	assert.Equal(t, "79.9% new code coverage (min 80.0%)", outcome.Detail())
}

func TestMinNewCodeCoverageNamesTheFilesWhoseNewLinesNoTestCovered(t *testing.T) {
	strategy, err := qualitygate.NewMinNewCodeCoverage(80)
	require.NoError(t, err)
	content, err := coverage.NewPatchContent(7, 10, coverage.Uncovered("b.go", "a.go"))
	require.NoError(t, err)

	outcome := strategy.Evaluate(content)

	assert.False(t, outcome.Passed())
	assert.Contains(t, outcome.Detail(), "new lines not covered in: a.go, b.go")
}
