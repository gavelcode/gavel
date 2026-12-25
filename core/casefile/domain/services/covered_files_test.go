package services_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type fakeCoverageSources struct {
	languages  map[string]string
	notSource  map[string]bool
	executable map[string][]int
}

func (f fakeCoverageSources) CountsAsSource(file string) bool { return !f.notSource[file] }
func (f fakeCoverageSources) LanguageOf(file string) string   { return f.languages[file] }
func (f fakeCoverageSources) ExecutableLinesOf(file string) []int {
	return f.executable[file]
}

func pathsOf(files []coverage.File) []string {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path())
	}
	return paths
}

func TestCountedFilesNeverCountsWhatIsNotSource(t *testing.T) {
	code := fakeCoverageSources{notSource: map[string]bool{"a_test.go": true, "gen.go": true}}
	reported := []coverage.File{
		coverage.NewFile("a_test.go", "go", map[int]int{1: 1}),
		coverage.NewSummarizedFile("gen.go", "go", 4, 4),
		coverage.NewSummarizedFile("gen.go", "go", 0, 0),
		coverage.NewFile("a.go", "go", map[int]int{1: 1}),
	}

	counted := services.CountedFiles(code, reported, nil, true)

	assert.Equal(t, []string{"a.go"}, pathsOf(counted))
}

func TestCountedFilesKeepsFilesWithLinesOrTotals(t *testing.T) {
	reported := []coverage.File{
		coverage.NewFile("a.go", "go", map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", "go", 5, 2),
		coverage.NewSummarizedFile("", "", 3, 1),
	}

	counted := services.CountedFiles(fakeCoverageSources{}, reported, nil, true)

	assert.Equal(t, []string{"a.go", "b.go", ""}, pathsOf(counted))
}

func TestCountedFilesAddsAFileWithoutLinesOfAMeasuredLanguageAtZero(t *testing.T) {
	code := fakeCoverageSources{
		languages:  map[string]string{"a.go": "go", "b.go": "go"},
		executable: map[string][]int{"b.go": {2, 5}},
	}
	reported := []coverage.File{
		coverage.NewFile("a.go", "go", map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", "go", 0, 0),
	}

	counted := services.CountedFiles(code, reported, nil, true)

	assert.Equal(t, []string{"a.go", "b.go"}, pathsOf(counted))
	assert.Equal(t, map[int]int{2: 0, 5: 0}, counted[1].Lines())
	assert.True(t, counted[1].NotRunByAnyTest())
}

func TestCountedFilesAddsAFileWithoutLinesOfADeclaredLanguage(t *testing.T) {
	code := fakeCoverageSources{
		languages:  map[string]string{"a.go": "go", "m.py": "python"},
		executable: map[string][]int{"m.py": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("a.go", "go", map[int]int{1: 1}),
		coverage.NewSummarizedFile("m.py", "python", 0, 0),
	}

	assert.Equal(t, []string{"a.go"}, pathsOf(services.CountedFiles(code, reported, nil, true)))
	assert.Equal(t, []string{"a.go", "m.py"}, pathsOf(services.CountedFiles(code, reported, []string{"python"}, true)))
}

func TestCountedFilesNeverAddsTypeScriptNorJavaScriptWithoutLines(t *testing.T) {
	code := fakeCoverageSources{
		languages:  map[string]string{"a.ts": "typescript", "b.js": "javascript"},
		executable: map[string][]int{"a.ts": {1}, "b.js": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("c.ts", "typescript", map[int]int{1: 1}),
		coverage.NewSummarizedFile("a.ts", "typescript", 0, 0),
		coverage.NewSummarizedFile("b.js", "javascript", 0, 0),
	}

	counted := services.CountedFiles(code, reported, []string{"typescript", "javascript"}, true)

	assert.Equal(t, []string{"c.ts"}, pathsOf(counted))
}

func TestCountedFilesAddsNothingWhenTheReportMeasuredNothing(t *testing.T) {
	code := fakeCoverageSources{
		languages:  map[string]string{"b.go": "go"},
		executable: map[string][]int{"b.go": {1}},
	}
	reported := []coverage.File{coverage.NewSummarizedFile("b.go", "go", 0, 0)}

	assert.Empty(t, services.CountedFiles(code, reported, []string{"go"}, true))
}

func TestCountedFilesLooksInNoSourcesWithoutWorkspace(t *testing.T) {
	code := fakeCoverageSources{
		languages:  map[string]string{"a.go": "go", "b.go": "go"},
		executable: map[string][]int{"b.go": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("a.go", "go", map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", "go", 0, 0),
	}

	assert.Equal(t, []string{"a.go"}, pathsOf(services.CountedFiles(code, reported, nil, false)))
}

func TestCountedFilesSkipsALinelessFileWithUnknownLanguageOrNoExecutableLines(t *testing.T) {
	code := fakeCoverageSources{
		languages:  map[string]string{"a.go": "go", "b.go": "go"},
		executable: map[string][]int{},
	}
	reported := []coverage.File{
		coverage.NewFile("a.go", "go", map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", "go", 0, 0),
		coverage.NewSummarizedFile("c.xyz", "", 0, 0),
	}

	assert.Equal(t, []string{"a.go"}, pathsOf(services.CountedFiles(code, reported, []string{"go"}, true)))
}
