package services_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type fakeCoverageSources struct {
	generated  map[string]bool
	executable map[string][]int
	unreadable map[string]error
	testLines  map[string][]int
	testFailed map[string]error
}

func (f fakeCoverageSources) TestLinesOf(file string) ([]int, error) {
	return f.testLines[file], f.testFailed[file]
}

func (f fakeCoverageSources) DeclaresItselfGenerated(file string) (bool, error) {
	return f.generated[file], f.unreadable[file]
}

func (f fakeCoverageSources) ExecutableLinesOf(file string) ([]int, error) {
	return f.executable[file], f.unreadable[file]
}

func countedFiles(t *testing.T, code services.CoverageSources, reported []coverage.File, declared []coverage.Language) []coverage.File {
	t.Helper()
	counted, err := services.CountedFiles(code, reported, declared)
	require.NoError(t, err)
	return counted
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

	counted := countedFiles(t, code, reported, nil)

	assert.Equal(t, []string{"a.go"}, pathsOf(counted))
}

func TestCountedFilesNeverCountsATestOrGeneratedPathWhateverTheSourceSays(t *testing.T) {
	reported := []coverage.File{
		coverage.NewFile("a_test.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewFile("api.gen.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
	}

	counted := countedFiles(t, fakeCoverageSources{}, reported, nil)

	assert.Equal(t, []string{"a.go"}, pathsOf(counted))
}

func TestCountedFilesKeepsFilesWithLinesOrTotals(t *testing.T) {
	reported := []coverage.File{
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 5, 2),
		coverage.NewSummarizedFile("", coverage.NewLanguage(""), 3, 1),
	}

	counted := countedFiles(t, fakeCoverageSources{}, reported, nil)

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

	counted := countedFiles(t, code, reported, nil)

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

	assert.Equal(t, []string{"a.go"}, pathsOf(countedFiles(t, code, reported, nil)))
	assert.Equal(t, []string{"a.go", "m.py"}, pathsOf(countedFiles(t, code, reported, coverage.LanguagesOf([]string{"python"}))))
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

	counted := countedFiles(t, code, reported, coverage.LanguagesOf([]string{"rust", "typescript", "javascript"}))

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

	assert.Equal(t, []string{"c.ts", "a.ts"}, pathsOf(countedFiles(t, code, reported, nil)))
}

func TestCountedFilesIgnoresATypeScriptFileWithoutLinesWhenTypeScriptIsNeitherDeclaredNorMeasured(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"a.ts": {1}},
	}
	reported := []coverage.File{
		coverage.NewFile("c.rs", coverage.NewLanguage("rust"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("a.ts", coverage.NewLanguage("typescript"), 0, 0),
	}

	assert.Equal(t, []string{"c.rs"}, pathsOf(countedFiles(t, code, reported, coverage.LanguagesOf([]string{"rust"}))))
}

func TestCountedFilesAddsNothingWhenTheReportMeasuredNothing(t *testing.T) {
	code := fakeCoverageSources{
		executable: map[string][]int{"b.go": {1}},
	}
	reported := []coverage.File{coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 0, 0)}

	assert.Empty(t, countedFiles(t, code, reported, coverage.LanguagesOf([]string{"go"})))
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

	assert.Equal(t, []string{"a.go"}, pathsOf(countedFiles(t, code, reported, coverage.LanguagesOf([]string{"go"}))))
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

	counted := countedFiles(t, code, reported, coverage.LanguagesOf([]string{"rust", "typescript"}))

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

	assert.Equal(t, []string{"c.rs"}, pathsOf(countedFiles(t, code, reported, coverage.LanguagesOf([]string{"javascript"}))))
}

func TestCountedFilesTakesAFileThatIsNotThereAsOneItCannotCount(t *testing.T) {
	code := fakeCoverageSources{unreadable: map[string]error{"gone.go": services.ErrSourceNotThere}}
	reported := []coverage.File{
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("gone.go", coverage.NewLanguage("go"), 0, 0),
	}

	counted, err := services.CountedFiles(code, reported, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, pathsOf(counted))
}

func TestCountedFilesFailsWhenAFileCannotBeReadInsteadOfLeavingItOut(t *testing.T) {
	cause := errors.New("permission denied")
	reported := []coverage.File{
		coverage.NewFile("a.go", coverage.NewLanguage("go"), map[int]int{1: 1}),
		coverage.NewSummarizedFile("b.go", coverage.NewLanguage("go"), 0, 0),
	}

	for name, code := range map[string]fakeCoverageSources{
		"to see whether it is generated": {unreadable: map[string]error{"a.go": cause}},
		"to list its executable lines":   {unreadable: map[string]error{"b.go": cause}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := services.CountedFiles(code, reported, nil)

			require.ErrorIs(t, err, cause)
		})
	}
}

func TestCountedFilesLeavesTheTestCodeOfAFileOutOfItsLines(t *testing.T) {
	code := fakeCoverageSources{testLines: map[string][]int{"src/lib.rs": {3, 4}}}
	reported := []coverage.File{
		coverage.NewFile("src/lib.rs", coverage.NewLanguage("rust"), map[int]int{1: 1, 2: 0, 3: 1, 4: 1}),
	}

	counted := countedFiles(t, code, reported, nil)

	require.Len(t, counted, 1)
	assert.Equal(t, map[int]int{1: 1, 2: 0}, counted[0].Lines())
}

func TestCountedFilesDoesNotCountAFileThatIsOnlyTestCode(t *testing.T) {
	code := fakeCoverageSources{
		testLines:  map[string][]int{"src/helpers.rs": {1, 2, 3}},
		executable: map[string][]int{"src/helpers.rs": {1, 2}},
	}
	reported := []coverage.File{
		coverage.NewFile("src/lib.rs", coverage.NewLanguage("rust"), map[int]int{1: 1}),
		coverage.NewFile("src/helpers.rs", coverage.NewLanguage("rust"), map[int]int{1: 1, 2: 1}),
	}

	counted := countedFiles(t, code, reported, nil)

	assert.Equal(t, []string{"src/lib.rs"}, pathsOf(counted))
}

func TestCountedFilesCountsTheLinesOfAFileWhoseTestCodeCannotBeRead(t *testing.T) {
	code := fakeCoverageSources{testFailed: map[string]error{"src/lib.rs": services.ErrSourceNotThere}}
	reported := []coverage.File{
		coverage.NewFile("src/lib.rs", coverage.NewLanguage("rust"), map[int]int{1: 1, 2: 0}),
	}

	counted := countedFiles(t, code, reported, nil)

	require.Len(t, counted, 1)
	assert.Equal(t, map[int]int{1: 1, 2: 0}, counted[0].Lines())
}

func TestCountedFilesKeepsTheTotalsOfAFileThatHasNoLines(t *testing.T) {
	code := fakeCoverageSources{testLines: map[string][]int{"a.rs": {1, 2}}}
	reported := []coverage.File{coverage.NewSummarizedFile("a.rs", coverage.NewLanguage("rust"), 5, 2)}

	counted := countedFiles(t, code, reported, nil)

	require.Len(t, counted, 1)
	assert.Equal(t, 5, counted[0].TotalLines())
}

func TestCountedFilesFailsWhenTheTestCodeOfAFileCannotBeRead(t *testing.T) {
	cause := errors.New("permission denied")
	code := fakeCoverageSources{testFailed: map[string]error{"a.rs": cause}}
	reported := []coverage.File{coverage.NewFile("a.rs", coverage.NewLanguage("rust"), map[int]int{1: 1})}

	_, err := services.CountedFiles(code, reported, nil)

	require.ErrorIs(t, err, cause)
}
