package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func TestNewFileCoverageExposesItsParts(t *testing.T) {
	entry, err := standing.NewFileCoverage("src/main.go", []int{1, 2, 3}, []int{4, 5})
	require.NoError(t, err)

	assert.Equal(t, "src/main.go", entry.Path())
	assert.Equal(t, []int{1, 2, 3}, entry.Covered())
	assert.Equal(t, []int{4, 5}, entry.Uncovered())
}

func TestNewFileCoverageRejectsBlankPath(t *testing.T) {
	for _, path := range []string{"", "   "} {
		_, err := standing.NewFileCoverage(path, []int{1}, []int{2})

		require.ErrorIs(t, err, standing.ErrInvalidStanding)
		assert.Equal(t, failure.Validation, failure.Of(err))
	}
}

func TestFileCoverageDefensiveCopy(t *testing.T) {
	covered := []int{1, 2, 3}
	uncovered := []int{4, 5}
	entry, err := standing.NewFileCoverage("f.go", covered, uncovered)
	require.NoError(t, err)

	covered[0] = 99
	uncovered[0] = 99
	assert.Equal(t, []int{1, 2, 3}, entry.Covered())
	assert.Equal(t, []int{4, 5}, entry.Uncovered())

	got := entry.Covered()
	got[0] = 99
	assert.Equal(t, []int{1, 2, 3}, entry.Covered())
	got = entry.Uncovered()
	got[0] = 99
	assert.Equal(t, []int{4, 5}, entry.Uncovered())
}

func TestFileCoverageKeepsNilLinesNil(t *testing.T) {
	entry, err := standing.NewFileCoverage("f.go", nil, nil)
	require.NoError(t, err)

	assert.Nil(t, entry.Covered())
	assert.Nil(t, entry.Uncovered())
}
