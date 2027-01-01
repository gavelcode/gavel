package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestFileWithLinesCountsByHits(t *testing.T) {
	file := coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 3, 2: 0, 3: 1})

	assert.Equal(t, 3, file.TotalLines())
	assert.Equal(t, 2, file.CoveredLines())
	assert.True(t, file.HasLines())
	assert.False(t, file.NotRunByAnyTest())
}

func TestFileWithLinesIgnoresItsSummary(t *testing.T) {
	file := coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 0})

	assert.Equal(t, 1, file.TotalLines())
	assert.Equal(t, 0, file.CoveredLines())
}

func TestSummarizedFileCountsByItsTotals(t *testing.T) {
	file := coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 10, 4)

	assert.Equal(t, 10, file.TotalLines())
	assert.Equal(t, 4, file.CoveredLines())
	assert.True(t, file.HasLines())
	assert.Empty(t, file.Lines())
}

func TestFileWithoutLinesNorTotalsHasNoLines(t *testing.T) {
	file := coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 0, 0)

	assert.False(t, file.HasLines())
	assert.False(t, file.NotRunByAnyTest())
}

func TestFileWithCountableLinesAndNoneCoveredIsNotRunByAnyTest(t *testing.T) {
	assert.True(t, coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 0, 2: 0}).NotRunByAnyTest())
	assert.True(t, coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 5, 0).NotRunByAnyTest())
	assert.False(t, coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 5, 1).NotRunByAnyTest())
}

func TestFileWithoutPathIsNeverNotRunByAnyTest(t *testing.T) {
	assert.False(t, coverage.NewFile("", coverage.NewLanguage(""), map[int]int{1: 0}).NotRunByAnyTest())
	assert.False(t, coverage.NewSummarizedFile("", coverage.NewLanguage(""), 5, 0).NotRunByAnyTest())
}

func TestFileLanguage(t *testing.T) {
	assert.Equal(t, coverage.NewLanguage("go"), coverage.NewFile("a.go", coverage.NewLanguage("go"), nil).Language())
	assert.Equal(t, coverage.NewLanguage("other"), coverage.NewFile("a.xyz", coverage.NewLanguage(""), nil).Language())
	assert.True(t, coverage.NewFile("", coverage.NewLanguage(""), nil).Language().IsZero())
	assert.True(t, coverage.NewFile("", coverage.NewLanguage("go"), nil).Language().IsZero())
}

func TestFileCopiesItsLinesInAndOut(t *testing.T) {
	lines := map[int]int{1: 1}
	file := coverage.NewFile("a.go", coverage.NewLanguage("go"), lines)
	lines[2] = 1
	file.Lines()[3] = 1

	assert.Equal(t, map[int]int{1: 1}, file.Lines())
}

func TestFileWithoutCoverageHasAllItsExecutableLinesAtZero(t *testing.T) {
	file := coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 9, 9).WithoutCoverage([]int{4, 7})

	assert.Equal(t, "a.go", file.Path())
	assert.Equal(t, coverage.NewLanguage("go"), file.Language())
	assert.Equal(t, map[int]int{4: 0, 7: 0}, file.Lines())
	assert.Equal(t, 2, file.TotalLines())
	assert.Equal(t, 0, file.CoveredLines())
}

func TestAFileCountsNothingBelowLineOne(t *testing.T) {
	file := coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{0: 1, -3: 0, 1: 1, 2: 0})

	assert.Equal(t, 2, file.TotalLines())
	assert.Equal(t, 1, file.CoveredLines())
	assert.Equal(t, map[int]int{1: 1, 2: 0}, file.Lines())
}

func TestAFileWithoutCoverageCountsNothingBelowLineOne(t *testing.T) {
	file := coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 9, 9).WithoutCoverage([]int{0, 4, 7})

	assert.Equal(t, map[int]int{4: 0, 7: 0}, file.Lines())
}

func TestAFileSplitsItsOwnLinesInOrder(t *testing.T) {
	file := coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{10: 1, 2: 1, 7: 0, 1: 0, 5: 3})

	assert.Equal(t, []int{2, 5, 10}, file.CoveredLineNumbers())
	assert.Equal(t, []int{1, 7}, file.UncoveredLineNumbers())
}

func TestTheLinesOfAFileThatOnlyHasATotalAreNotKnown(t *testing.T) {
	file := coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 10, 4)

	assert.Empty(t, file.CoveredLineNumbers())
	assert.Empty(t, file.UncoveredLineNumbers())
}

func TestFileWithoutLinesKeepsTheOthersWithTheirHits(t *testing.T) {
	file := coverage.NewFile("a.rs", coverage.NewLanguage("rust"), map[int]int{1: 3, 2: 0, 3: 1, 4: 2})

	kept := file.WithoutLines([]int{3, 4, 9})

	assert.Equal(t, map[int]int{1: 3, 2: 0}, kept.Lines())
	assert.Equal(t, "a.rs", kept.Path())
	assert.Equal(t, coverage.NewLanguage("rust"), kept.Language())
	assert.Equal(t, 4, file.TotalLines())
}

func TestFileWithoutEveryLineHasNone(t *testing.T) {
	file := coverage.NewFile("a.rs", coverage.NewLanguage("rust"), map[int]int{1: 3, 2: 0})

	assert.False(t, file.WithoutLines([]int{1, 2}).HasLines())
}

func TestFileWithoutLinesKeepsTheTotalsOfASummarizedFile(t *testing.T) {
	file := coverage.NewSummarizedFile("a.rs", coverage.NewLanguage("rust"), 5, 2)

	kept := file.WithoutLines([]int{1, 2})

	assert.Equal(t, 5, kept.TotalLines())
	assert.Equal(t, 2, kept.CoveredLines())
}
