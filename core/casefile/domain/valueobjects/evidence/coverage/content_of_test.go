package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestContentOfTotalsTheFiles(t *testing.T) {
	content, err := coverage.NewContentOf(
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1, 2: 0}),
		coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 10, 5),
	)

	require.NoError(t, err)
	assert.Equal(t, 12, content.TotalLines())
	assert.Equal(t, 6, content.CoveredLines())
}

func TestContentOfGroupsByLanguageSorted(t *testing.T) {
	content, err := coverage.NewContentOf(
		coverage.NewSummarizedFile("a.py", coverage.NewLanguage("python"), 4, 2),
		coverage.NewSummarizedFile("a.go", coverage.NewLanguage("go"), 10, 5),
		coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 2, 2),
		coverage.NewSummarizedFile("c.xyz", coverage.NewLanguage(""), 3, 0),
	)

	require.NoError(t, err)
	names := make([]string, 0, len(content.ByLanguage()))
	totals := map[string]int{}
	for _, stats := range content.ByLanguage() {
		names = append(names, stats.Language().String())
		totals[stats.Language().String()] = stats.TotalLines()
	}
	assert.Equal(t, []string{"go", "other", "python"}, names)
	assert.Equal(t, 12, totals["go"])
	assert.Equal(t, 3, totals["other"])
}

func TestContentOfCountsLinesWithoutPathInTheTotalButNoLanguage(t *testing.T) {
	content, err := coverage.NewContentOf(coverage.NewSummarizedFile("", coverage.NewLanguage(""), 7, 3))

	require.NoError(t, err)
	assert.Equal(t, 7, content.TotalLines())
	assert.Equal(t, 3, content.CoveredLines())
	assert.Empty(t, content.ByLanguage())
}

func TestContentOfNamesTheFilesNotRunByAnyTestSorted(t *testing.T) {
	content, err := coverage.NewContentOf(
		coverage.NewSummarizedFile("z.go", coverage.NewLanguage("go"), 3, 0),
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 0}),
		coverage.NewSummarizedFile("m.go", coverage.NewLanguage("go"), 3, 1),
		coverage.NewSummarizedFile("e.go", coverage.NewLanguage("go"), 0, 0),
	)

	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "z.go"}, content.UntestedFiles())
}
