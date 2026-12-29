package standing_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func mustFile(t *testing.T, path string, covered, uncovered []int) standing.FileCoverage {
	t.Helper()
	file, err := standing.NewFileCoverage(path, covered, uncovered)
	require.NoError(t, err)
	return file
}

func TestNewCoverageIsMeasured(t *testing.T) {
	coverage, err := standing.NewCoverage(85.5, []standing.FileCoverage{mustFile(t, "f.go", []int{1}, []int{2})})
	require.NoError(t, err)

	percent, measured := coverage.Percent()
	assert.True(t, measured)
	assert.InDelta(t, 85.5, percent, 0.001)
	assert.True(t, coverage.IsMeasured())
	require.Len(t, coverage.Files(), 1)
	assert.Equal(t, "f.go", coverage.Files()[0].Path())
}

func TestNewCoverageAcceptsTheBounds(t *testing.T) {
	for _, percent := range []float64{0, 100} {
		coverage, err := standing.NewCoverage(percent, nil)

		require.NoError(t, err)
		got, measured := coverage.Percent()
		assert.True(t, measured)
		assert.InDelta(t, percent, got, 0.001)
	}
}

func TestNewCoverageRejectsPercentOutsideRange(t *testing.T) {
	for _, percent := range []float64{-0.1, 100.1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := standing.NewCoverage(percent, nil)

		require.ErrorIs(t, err, standing.ErrInvalidStanding)
		assert.Equal(t, failure.Validation, failure.Of(err))
	}
}

func TestUnmeasuredCoverageHasNoPercent(t *testing.T) {
	coverage := standing.Unmeasured()

	percent, measured := coverage.Percent()
	assert.False(t, measured)
	assert.Zero(t, percent)
	assert.False(t, coverage.IsMeasured())
	assert.Empty(t, coverage.Files())
	assert.Equal(t, standing.Coverage{}, coverage)
}

func TestCoverageDefensiveCopyOfFiles(t *testing.T) {
	files := []standing.FileCoverage{mustFile(t, "f.go", []int{1}, nil)}
	coverage, err := standing.NewCoverage(50, files)
	require.NoError(t, err)

	files[0] = standing.FileCoverage{}
	assert.Equal(t, "f.go", coverage.Files()[0].Path())

	got := coverage.Files()
	got[0] = standing.FileCoverage{}
	assert.Equal(t, "f.go", coverage.Files()[0].Path())
}

func TestCoverageWithoutFilesReturnsNil(t *testing.T) {
	coverage, err := standing.NewCoverage(50, nil)
	require.NoError(t, err)

	assert.Nil(t, coverage.Files())
}

func TestWithFilesAddsTheDetailAndKeepsWhatTheCoverageMeasuredOver(t *testing.T) {
	scope := scopeOf(t, "//backend/...")
	coverage, err := standing.NewCoverage(80, nil)
	require.NoError(t, err)

	detailed, err := coverage.MeasuredOver(scope).WithFiles([]standing.FileCoverage{mustFile(t, "f.go", []int{1}, []int{2})})

	require.NoError(t, err)
	percent, measured := detailed.Percent()
	assert.True(t, measured)
	assert.InDelta(t, 80.0, percent, 0.001)
	require.Len(t, detailed.Files(), 1)
	kept, scoped := detailed.Scope()
	require.True(t, scoped)
	assert.True(t, scope.Equal(kept))
}

func TestWithFilesOfACoverageNobodyMeasuredIsRefused(t *testing.T) {
	_, err := standing.Unmeasured().WithFiles([]standing.FileCoverage{mustFile(t, "f.go", []int{1}, nil)})

	require.ErrorIs(t, err, standing.ErrInvalidStanding)
}

func TestACoverageSaysWhetherItHasTheDetailByFile(t *testing.T) {
	plain, err := standing.NewCoverage(80, nil)
	require.NoError(t, err)
	detailed, err := plain.WithFiles([]standing.FileCoverage{mustFile(t, "f.go", []int{1}, nil)})
	require.NoError(t, err)

	assert.False(t, plain.HasFiles())
	assert.True(t, detailed.HasFiles())
	assert.True(t, plain.KnownToHaveFiles().HasFiles(), "a coverage that was told to have its files elsewhere says so")
	assert.False(t, standing.Unmeasured().KnownToHaveFiles().HasFiles(), "nobody measured it, so there is no detail")
}

func measuredAt(t *testing.T, percent float64) standing.Coverage {
	t.Helper()
	coverage, err := standing.NewCoverage(percent, nil)
	require.NoError(t, err)
	return coverage
}

func TestTheChangeOfCoverageIsRoundedAndNeedsBothMeasured(t *testing.T) {
	change, known := measuredAt(t, 80).ChangeFrom(measuredAt(t, 79.9))
	assert.True(t, known)
	assert.Equal(t, 0.1, change)

	_, known = measuredAt(t, 80).ChangeFrom(standing.Unmeasured())
	assert.False(t, known)
	_, known = standing.Unmeasured().ChangeFrom(measuredAt(t, 80))
	assert.False(t, known)
}

func TestTheChangeOfCoverageIsUnknownAcrossAnotherScope(t *testing.T) {
	same := measuredAt(t, 90).MeasuredOver(scopeOf(t, "//core/..."))

	_, knownOverTheSame := same.ChangeFrom(measuredAt(t, 60).MeasuredOver(scopeOf(t, "//core/...")))
	_, knownOverAnother := same.ChangeFrom(measuredAt(t, 60).MeasuredOver(scopeOf(t, "//apps/...")))
	_, knownWithoutScope := same.ChangeFrom(measuredAt(t, 60))

	assert.True(t, knownOverTheSame)
	assert.False(t, knownOverAnother)
	assert.True(t, knownWithoutScope, "a coverage that does not say its scope is not refused")
}
