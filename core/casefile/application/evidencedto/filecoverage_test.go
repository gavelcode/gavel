package evidencedto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func fileOf(path string, lines map[int]int) coverage.File {
	return coverage.NewFile(path, coverage.NewLanguage("go"), lines)
}

func TestFileCoverageOf_NoFiles(t *testing.T) {
	assert.Empty(t, evidencedto.FileCoverageOf(nil))
}

func TestFileCoverageOf_SplitsCoveredAndUncovered(t *testing.T) {
	got := evidencedto.FileCoverageOf([]coverage.File{fileOf("main.go", map[int]int{3: 0, 1: 2, 2: 1})})

	want := []evidencedto.FileCoverage{
		{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{3}},
	}
	assert.Equal(t, want, got)
}

func TestFileCoverageOf_SortsFilesByPath(t *testing.T) {
	got := evidencedto.FileCoverageOf([]coverage.File{
		fileOf("b.go", map[int]int{1: 1}),
		fileOf("a.go", map[int]int{1: 0}),
		fileOf("c.go", map[int]int{1: 1}),
	})

	paths := []string{got[0].FilePath, got[1].FilePath, got[2].FilePath}
	assert.Equal(t, []string{"a.go", "b.go", "c.go"}, paths)
}

func TestFileCoverageOf_SortsLineNumbers(t *testing.T) {
	got := evidencedto.FileCoverageOf([]coverage.File{fileOf("main.go", map[int]int{10: 1, 2: 1, 7: 0, 1: 0, 5: 1})})

	assert.Equal(t, []int{2, 5, 10}, got[0].Covered)
	assert.Equal(t, []int{1, 7}, got[0].Uncovered)
}

func TestFileCoverageOf_SaysTheSameTotalAsTheFile(t *testing.T) {
	file := fileOf("main.go", map[int]int{0: 1, 2: 1, 3: 0})

	got := evidencedto.FileCoverageOf([]coverage.File{file})

	assert.Equal(t, file.TotalLines(), got[0].TotalLines())
	assert.Equal(t, file.CoveredLines(), got[0].CoveredLines())
}

func TestFileCoverage_SaysItsLinesAndItsPercentage(t *testing.T) {
	file := evidencedto.FileCoverage{FilePath: "main.go", Covered: []int{1, 2}, Uncovered: []int{3}}

	assert.Equal(t, 2, file.CoveredLines())
	assert.Equal(t, 3, file.TotalLines())
	assert.InDelta(t, 66.666666, file.Percent(), 0.00001)
	assert.Zero(t, evidencedto.FileCoverage{}.Percent())
}
