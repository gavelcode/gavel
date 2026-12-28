package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestFileLinesAreSortedAndDistinct(t *testing.T) {
	lines := coverage.NewFileLines([]int{3, 1, 3}, []int{5, 4, 5})

	assert.Equal(t, []int{1, 3}, lines.Covered())
	assert.Equal(t, []int{4, 5}, lines.Uncovered())
}

func TestALineThatIsCoveredIsNotUncovered(t *testing.T) {
	lines := coverage.NewFileLines([]int{1, 2}, []int{2, 3})

	assert.Equal(t, []int{1, 2}, lines.Covered())
	assert.Equal(t, []int{3}, lines.Uncovered())
}

func TestTwoCoveragesOfAFileCoverTheLinesAnyOfThemCovers(t *testing.T) {
	first := coverage.NewFileLines([]int{1}, []int{2, 3})
	second := coverage.NewFileLines([]int{2}, []int{1, 3, 4})

	merged := first.Merge(second)

	assert.Equal(t, []int{1, 2}, merged.Covered())
	assert.Equal(t, []int{3, 4}, merged.Uncovered())
}

func TestMergingDoesNotDependOnTheOrderNorOnRepeating(t *testing.T) {
	first := coverage.NewFileLines([]int{1}, []int{2})
	second := coverage.NewFileLines([]int{2, 5}, []int{6})

	assert.True(t, first.Merge(second).Equal(second.Merge(first)))
	assert.True(t, first.Merge(first).Equal(first))
	assert.True(t, first.Merge(second).Merge(second).Equal(first.Merge(second)))
}

func TestFileLinesDoNotChangeWhenTheSlicesTheyWereMadeFromChange(t *testing.T) {
	covered := []int{1, 2}
	lines := coverage.NewFileLines(covered, nil)

	covered[0] = 9
	lines.Covered()[1] = 8

	assert.Equal(t, []int{1, 2}, lines.Covered())
}
