package services_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type fakeCoverageSources struct {
	generated  map[string]bool
	executable map[string][]int
}

func (f fakeCoverageSources) DeclaresItselfGenerated(file string) bool { return f.generated[file] }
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
	code := fakeCoverageSources{generated: map[string]bool{"gen.go": true}}
	reported := []coverage.File{
		coverage.NewFile("a_test.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("gen.go", coverage.NewLanguage("go"), 4, 4),
		coverage.NewSummarizedFile("gen.go", coverage.NewLanguage("go"), 0, 0),
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
	}

	counted := services.CountedFiles(code, reported, nil)

	assert.Equal(t, []string{"a.go"}, pathsOf(counted))
}

func TestCountedFilesNeverCountsATestOrGeneratedPathWhateverTheSourceSays(t *testing.T) {
	reported := []coverage.File{
		coverage.NewFile("a_test.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewFile("api.gen.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
	}

	counted := services.CountedFiles(fakeCoverageSources{}, reported, nil)

	assert.Equal(t, []string{"a.go"}, pathsOf(counted))
}

func TestCountedFilesNeverCountsWhatTheBuildOutputHolds(t *testing.T) {
	reported := []coverage.File{
		coverage.NewFile("/home/ci/.cache/bazel/abc/execroot/_main/bazel-out/k8-fastbuild/bin/core/orders.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewFile("core/orders.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
	}

	counted := services.CountedFiles(fakeCoverageSources{}, reported, nil)

	assert.Equal(t, []string{"core/orders.go"}, pathsOf(counted))
}

func TestCountedFilesKeepsFilesWithLinesOrTotals(t *testing.T) {
	reported := []coverage.File{
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 5, 2),
		coverage.NewSummarizedFile("", coverage.NewLanguage(""), 3, 1),
	}

	counted := services.CountedFiles(fakeCoverageSources{}, reported, nil)

	assert.Equal(t, []string{"a.go", "b.go", ""}, pathsOf(counted))
}

func TestCountedFilesAddsAFileWithoutLinesOfAMeasuredLanguageAtZero(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"b.go": {2, 5}},
	}
	reported := []coverage.File{
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 0, 0),
	}

	counted := services.CountedFiles(code, reported, nil)

	assert.Equal(t, []string{"a.go", "b.go"}, pathsOf(counted))
	assert.Equal(t, map[int]int{2: 0, 5: 0}, counted[1].Lines())
	assert.True(t, counted[1].NotRunByAnyTest())
}

func TestCountedFilesAddsAFileWithoutLinesOfADeclaredLanguage(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"m.py": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("m.py", coverage.NewLanguage("python"), 0, 0),
	}

	assert.Equal(t, []string{"a.go"}, pathsOf(services.CountedFiles(code, reported, nil)))
	assert.Equal(t, []string{"a.go", "m.py"}, pathsOf(services.CountedFiles(code, reported, coverage.LanguagesOf([]string{"python"}))))
}

func TestCountedFilesAddsATypeScriptOrJavaScriptFileWithoutLinesOfADeclaredLanguageAtZero(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"a.ts": {1, 3}, "b.js": {2}},
	}
	reported := []coverage.File{
		coverage.NewFile("c.rs", coverage.NewLanguage("rust"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("a.ts", coverage.NewLanguage("typescript"), 0, 0),
		coverage.NewSummarizedFile("b.js", coverage.NewLanguage("javascript"), 0, 0),
		coverage.NewSummarizedFile("t.ts", coverage.NewLanguage("typescript"), 0, 0),
	}

	counted := services.CountedFiles(code, reported, coverage.LanguagesOf([]string{"rust", "typescript", "javascript"}))

	assert.Equal(t, []string{"c.rs", "a.ts", "b.js"}, pathsOf(counted))
	assert.Equal(t, map[int]int{1: 0, 3: 0}, counted[1].Lines())
	assert.True(t, counted[1].NotRunByAnyTest())
	assert.True(t, counted[2].NotRunByAnyTest())
}

func TestCountedFilesAddsATypeScriptFileWithoutLinesWhenTypeScriptWasMeasuredEvenIfNotDeclared(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"a.ts": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("c.ts", coverage.NewLanguage("typescript"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("a.ts", coverage.NewLanguage("typescript"), 0, 0),
	}

	assert.Equal(t, []string{"c.ts", "a.ts"}, pathsOf(services.CountedFiles(code, reported, nil)))
}

func TestCountedFilesIgnoresATypeScriptFileWithoutLinesWhenTypeScriptIsNeitherDeclaredNorMeasured(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"a.ts": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("c.rs", coverage.NewLanguage("rust"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("a.ts", coverage.NewLanguage("typescript"), 0, 0),
	}

	assert.Equal(t, []string{"c.rs"}, pathsOf(services.CountedFiles(code, reported, coverage.LanguagesOf([]string{"rust"}))))
}

func TestCountedFilesAddsNothingWhenTheReportMeasuredNothing(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"b.go": {1}},
	}
	reported := []coverage.File{coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 0, 0)}

	assert.Empty(t, services.CountedFiles(code, reported, coverage.LanguagesOf([]string{"go"})))
}

func TestCountedFilesSkipsALinelessFileWithUnknownLanguageOrNoExecutableLines(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{},
	}
	reported := []coverage.File{
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 0, 0),
		coverage.NewSummarizedFile("c.xyz", coverage.NewLanguage(""), 0, 0),
	}

	assert.Equal(t, []string{"a.go"}, pathsOf(services.CountedFiles(code, reported, coverage.LanguagesOf([]string{"go"}))))
}

func TestCountedFilesCountsAJavaScriptFileWithoutLinesWhenTypeScriptIsDeclared(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"pay.js": {1, 2}},
	}
	reported := []coverage.File{
		coverage.NewFile("c.rs", coverage.NewLanguage("rust"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("pay.js", coverage.NewLanguage("javascript"), 0, 0),
		coverage.NewSummarizedFile("eslint.config.js", coverage.NewLanguage("javascript"), 0, 0),
	}

	counted := services.CountedFiles(code, reported, coverage.LanguagesOf([]string{"rust", "typescript"}))

	assert.Equal(t, []string{"c.rs", "pay.js"}, pathsOf(counted))
}

func TestCountedFilesDoesNotCountATypeScriptFileWhenOnlyJavaScriptIsDeclared(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"a.ts": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("c.rs", coverage.NewLanguage("rust"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("a.ts", coverage.NewLanguage("typescript"), 0, 0),
	}

	assert.Equal(t, []string{"c.rs"}, pathsOf(services.CountedFiles(code, reported, coverage.LanguagesOf([]string{"javascript"}))))
}
