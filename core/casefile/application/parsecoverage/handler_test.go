package parsecoverage_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func newHandler(parser parsecoverage.Parser, code parsecoverage.SourceCode) *parsecoverage.Handler {
	return parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": parser}, code)
}

func withLines(path string, hits ...int) parsecoverage.File {
	lines := make(map[int]int, len(hits))
	for index, hit := range hits {
		lines[index+1] = hit
	}
	return parsecoverage.File{Path: path, Lines: lines}
}

func withoutLines(path string) parsecoverage.File {
	return parsecoverage.File{Path: path}
}

func execute(t *testing.T, code *fakeSourceCode, query parsecoverage.Query, files ...parsecoverage.File) parsecoverage.Result {
	t.Helper()
	handler := newHandler(&fakeParser{parsed: parsecoverage.Parsed{Files: files}}, code)
	result, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)
	require.NotNil(t, result.Evidence.Coverage)
	return result
}

func queryOf(t *testing.T, opts ...parsecoverage.QueryOption) parsecoverage.Query {
	t.Helper()
	query, err := parsecoverage.NewQuery([]byte("TN:\n"), "lcov", "bazel", opts...)
	require.NoError(t, err)
	return query
}

func languagesOf(cov *evidencedto.Coverage) map[string][2]int {
	out := map[string][2]int{}
	for _, stats := range cov.ByLanguage {
		out[stats.Language] = [2]int{stats.TotalLines, stats.CoveredLines}
	}
	return out
}

func TestHandlerExecuteSuccessfulIngest(t *testing.T) {
	parser := &fakeParser{parsed: parsecoverage.Parsed{Files: []parsecoverage.File{
		withLines("a.go", 1, 1, 0, 1),
		{Path: "b.java", TotalLines: 6, CoveredLines: 4},
	}}}
	handler := newHandler(parser, newFakeSourceCode())

	result, err := handler.Execute(context.Background(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"))

	require.NoError(t, err)
	assert.Equal(t, 1, parser.calls)
	assert.Equal(t, evidence.SubtypeCoverage.String(), result.Evidence.Subtype)
	assert.Equal(t, "go-test", result.Evidence.Source)
	require.NotNil(t, result.Evidence.Coverage)
	assert.Equal(t, 10, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, 7, result.Evidence.Coverage.CoveredLines)
	assert.Equal(t, map[string][2]int{"go": {4, 3}, "java": {6, 4}}, languagesOf(result.Evidence.Coverage))
	assert.InDelta(t, 70.0, result.Percent, 0.001)
}

func TestHandlerExecuteReportsZeroPercentWithoutLines(t *testing.T) {
	result := execute(t, newFakeSourceCode(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"))

	assert.Zero(t, result.Percent)
	assert.Zero(t, result.Evidence.Coverage.TotalLines)
	assert.Zero(t, result.Evidence.Coverage.CoveredLines)
	assert.Empty(t, result.Evidence.Coverage.ByLanguage)
}

func TestHandlerExecuteUnknownFormat(t *testing.T) {
	parser := &fakeParser{}
	handler := newHandler(parser, newFakeSourceCode())

	_, err := handler.Execute(context.Background(), mustQuery(t, []byte("X"), "cobertura", "go-test"))

	require.ErrorIs(t, err, parsecoverage.ErrUnknownFormat)
	assert.Equal(t, 0, parser.calls)
}

func TestHandlerExecuteParserError(t *testing.T) {
	boom := errors.New("boom")
	handler := newHandler(&fakeParser{err: boom}, newFakeSourceCode())

	_, err := handler.Execute(context.Background(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"))

	require.ErrorIs(t, err, parsecoverage.ErrParseFailed)
	require.ErrorIs(t, err, boom)
}

func TestHandlerExecuteInvalidCoverageRejected(t *testing.T) {
	handler := newHandler(&fakeParser{parsed: parsecoverage.Parsed{Files: []parsecoverage.File{{Path: "a.go", TotalLines: 10, CoveredLines: 50}}}}, newFakeSourceCode())

	_, err := handler.Execute(context.Background(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"))

	require.Error(t, err)
}

func TestHandlerExecuteDispatchesByFormat(t *testing.T) {
	lcovParser := &fakeParser{}
	cobParser := &fakeParser{}
	handler := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": lcovParser, "cobertura": cobParser}, newFakeSourceCode())

	_, err := handler.Execute(context.Background(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"))
	require.NoError(t, err)

	assert.Equal(t, 1, lcovParser.calls)
	assert.Equal(t, 0, cobParser.calls)
}

func TestNewHandlerRejectsEmptyParsers(t *testing.T) {
	assert.Panics(t, func() { parsecoverage.NewHandler(nil, newFakeSourceCode()) })
	assert.Panics(t, func() { parsecoverage.NewHandler(map[string]parsecoverage.Parser{}, newFakeSourceCode()) })
}

func TestNewHandlerRejectsMissingSourceCode(t *testing.T) {
	assert.Panics(t, func() { parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": &fakeParser{}}, nil) })
}

func TestHandlerExecuteByFileHasTheLinesOfEveryFileThatWasMeasured(t *testing.T) {
	result := execute(t, newFakeSourceCode(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"),
		withLines("src/util.go", 1, 0),
		withLines("src/main.go", 1, 0, 1),
	)

	require.Len(t, result.Evidence.Coverage.ByFile, 2)
	assert.Equal(t, "src/main.go", result.Evidence.Coverage.ByFile[0].FilePath)
	assert.Equal(t, []int{1, 3}, result.Evidence.Coverage.ByFile[0].Covered)
	assert.Equal(t, []int{2}, result.Evidence.Coverage.ByFile[0].Uncovered)
	assert.Equal(t, "src/util.go", result.Evidence.Coverage.ByFile[1].FilePath)
}

func TestHandlerExecuteByFileLeavesOutTheFilesTheServerWouldRefuseAndKeepsTheirTotals(t *testing.T) {
	result := execute(t, newFakeSourceCode(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"),
		withLines("/usr/lib/x.go", 1, 0),
		withLines("../y.go", 1),
		withLines("./a.go", 1, 0),
		withLines("b.go", 1),
	)

	cov := result.Evidence.Coverage
	require.Len(t, cov.ByFile, 2)
	assert.Equal(t, "./a.go", cov.ByFile[0].FilePath)
	assert.Equal(t, "b.go", cov.ByFile[1].FilePath)
	assert.Equal(t, 6, cov.TotalLines)
}

func TestAFileWithoutLinesCountsItsExecutableLinesAsNotCovered(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["cmd/main.go"] = []int{5, 6, 9}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("a.go", 1, 1, 1, 1), withoutLines("cmd/main.go"))

	cov := result.Evidence.Coverage
	assert.Equal(t, 7, cov.TotalLines)
	assert.Equal(t, 4, cov.CoveredLines)
	assert.Equal(t, map[string][2]int{"go": {7, 4}}, languagesOf(cov))
	assert.Equal(t, []string{"cmd/main.go"}, cov.UntestedFiles)
	require.Len(t, cov.ByFile, 2)
	assert.Equal(t, evidencedto.FileCoverage{FilePath: "cmd/main.go", Covered: []int{}, Uncovered: []int{5, 6, 9}}, cov.ByFile[1])
	assert.InDelta(t, 4.0/7.0*100, result.Percent, 0.001)
}

func TestTotalsLanguagesAndFilesAgree(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["x/main.go"] = []int{1, 2, 3}
	code.executable["x/App.java"] = []int{1, 2}
	query := queryOf(t, parsecoverage.WithSources("/ws", []string{"java"}))

	result := execute(t, code, query, withLines("a.go", 1, 0), withLines("B.java", 0), withoutLines("x/main.go"), withoutLines("x/App.java"))

	cov := result.Evidence.Coverage
	var byLanguageTotal, byLanguageCovered, byFileTotal, byFileCovered int
	for _, stats := range cov.ByLanguage {
		byLanguageTotal += stats.TotalLines
		byLanguageCovered += stats.CoveredLines
	}
	for _, file := range cov.ByFile {
		byFileTotal += len(file.Covered) + len(file.Uncovered)
		byFileCovered += len(file.Covered)
	}
	assert.Equal(t, 8, cov.TotalLines)
	assert.Equal(t, 1, cov.CoveredLines)
	assert.Equal(t, cov.TotalLines, byLanguageTotal)
	assert.Equal(t, cov.CoveredLines, byLanguageCovered)
	assert.Equal(t, cov.TotalLines, byFileTotal)
	assert.Equal(t, cov.CoveredLines, byFileCovered)
}

func TestAFileThatCannotBeReadFailsTheCoverageInsteadOfRaisingIt(t *testing.T) {
	cause := errors.New("permission denied")
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	for name, code := range map[string]*fakeSourceCode{
		"whose lines are listed": func() *fakeSourceCode {
			code := newFakeSourceCode()
			code.unreadable = map[string]error{"cmd/main.go": cause}
			return code
		}(),
		"that may declare itself generated": func() *fakeSourceCode {
			code := newFakeSourceCode()
			code.unreadable = map[string]error{"a.go": cause}
			return code
		}(),
	} {
		t.Run(name, func(t *testing.T) {
			handler := newHandler(&fakeParser{parsed: parsecoverage.Parsed{Files: []parsecoverage.File{withLines("a.go", 1, 1), withoutLines("cmd/main.go")}}}, code)

			_, err := handler.Execute(context.Background(), query)

			require.ErrorIs(t, err, cause)
		})
	}
}

func TestAFileThatIsNotThereIsNotCounted(t *testing.T) {
	code := newFakeSourceCode()
	code.unreadable = map[string]error{"cmd/main.go": services.ErrSourceNotThere}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("a.go", 1, 1), withoutLines("cmd/main.go"))

	assert.Equal(t, 2, result.Evidence.Coverage.TotalLines)
	assert.Empty(t, result.Evidence.Coverage.UntestedFiles)
}

func TestAFileWithoutLinesAndWithoutExecutableLinesAddsNothing(t *testing.T) {
	code := newFakeSourceCode()
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("a.go", 1), withoutLines("types.go"))

	cov := result.Evidence.Coverage
	assert.Equal(t, 1, cov.TotalLines)
	assert.Empty(t, cov.UntestedFiles)
	assert.Len(t, cov.ByFile, 1)
}

func TestTestsAndGeneratedFilesNeverCountWhetherOrNotTheyHaveLines(t *testing.T) {
	code := newFakeSourceCode()
	code.notSource["api.gen.go"] = true
	code.notSource["a_test.go"] = true
	code.notSource["empty.gen.go"] = true
	code.executable["empty.gen.go"] = []int{1, 2}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("a.go", 1, 0), withLines("api.gen.go", 0, 0, 0), withLines("a_test.go", 1), withoutLines("empty.gen.go"))

	cov := result.Evidence.Coverage
	assert.Equal(t, 2, cov.TotalLines)
	assert.Equal(t, 1, cov.CoveredLines)
	assert.Empty(t, cov.UntestedFiles)
	require.Len(t, cov.ByFile, 1)
	assert.Equal(t, "a.go", cov.ByFile[0].FilePath)
	assert.Equal(t, map[string][2]int{"go": {2, 1}}, languagesOf(cov))
}

func TestFilesOfALanguageNobodyMeasuredNorDeclaredAreNotAdded(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["App.java"] = []int{1, 2}
	query := queryOf(t, parsecoverage.WithSources("/ws", []string{"go"}))

	result := execute(t, code, query, withLines("a.go", 1), withoutLines("App.java"))

	assert.Equal(t, 1, result.Evidence.Coverage.TotalLines)
	assert.Empty(t, result.Evidence.Coverage.UntestedFiles)
}

func TestFilesOfALanguageTheProjectDeclaresAreAddedEvenIfTheReportHasNoneOfIt(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["App.java"] = []int{1, 2}
	query := queryOf(t, parsecoverage.WithSources("/ws", []string{"go", "java"}))

	result := execute(t, code, query, withLines("a.go", 1), withoutLines("App.java"))

	assert.Equal(t, 3, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, []string{"App.java"}, result.Evidence.Coverage.UntestedFiles)
	assert.Equal(t, map[string][2]int{"go": {1, 1}, "java": {2, 0}}, languagesOf(result.Evidence.Coverage))
}

func TestFilesOfAMeasuredLanguageAreAddedEvenIfTheProjectDoesNotDeclareIt(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["b.go"] = []int{1}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("a.go", 1), withoutLines("b.go"))

	assert.Equal(t, 2, result.Evidence.Coverage.TotalLines)
}

func TestAFileOfTypeScriptOrJavaScriptWithoutLinesIsAddedAtZeroLikeAnyOtherLanguage(t *testing.T) {
	for language, files := range map[string][]string{"typescript": {"web/a.js", "web/a.ts"}, "javascript": {"web/a.js"}} {
		t.Run(language+" declared only", func(t *testing.T) {
			code := newFakeSourceCode()
			code.executable["web/a.ts"] = []int{1, 2}
			code.executable["web/a.js"] = []int{1, 2}
			query := queryOf(t, parsecoverage.WithSources("/ws", []string{"go", language}))

			result := execute(t, code, query, withLines("a.go", 1), withoutLines("web/a.ts"), withoutLines("web/a.js"))

			assert.Equal(t, 1+2*len(files), result.Evidence.Coverage.TotalLines)
			assert.Equal(t, files, result.Evidence.Coverage.UntestedFiles)
		})
	}
	t.Run("measured", func(t *testing.T) {
		code := newFakeSourceCode()
		code.executable["web/b.ts"] = []int{1, 2}
		query := queryOf(t, parsecoverage.WithSources("/ws", nil))

		result := execute(t, code, query, withLines("web/a.ts", 1), withoutLines("web/b.ts"))

		assert.Equal(t, 3, result.Evidence.Coverage.TotalLines)
		assert.Equal(t, []string{"web/b.ts"}, result.Evidence.Coverage.UntestedFiles)
	})
}

func TestAFileWhoseEveryLineIsAtZeroHitsIsNamedLikeOneWithoutLines(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["z.go"] = []int{1, 2}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query,
		withLines("b.go", 0, 0, 0),
		withLines("a.go", 1, 0),
		withLines("c.go", 1, 1),
		withoutLines("z.go"),
		parsecoverage.File{Path: "d.go", TotalLines: 5, CoveredLines: 0},
		parsecoverage.File{Path: "e.go", TotalLines: 5, CoveredLines: 2},
	)

	assert.Equal(t, []string{"b.go", "d.go", "z.go"}, result.Evidence.Coverage.UntestedFiles)
	assert.Equal(t, 19, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, 5, result.Evidence.Coverage.CoveredLines)
}

func TestAFileWithSomeLinesAtZeroHitsIsNotNamed(t *testing.T) {
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, newFakeSourceCode(), query, withLines("a.go", 0, 0, 1))

	assert.Empty(t, result.Evidence.Coverage.UntestedFiles)
}

func TestAGeneratedFileAtZeroHitsIsNotNamed(t *testing.T) {
	code := newFakeSourceCode()
	code.notSource["g.go"] = true
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("a.go", 1), withLines("g.go", 0, 0))

	assert.Empty(t, result.Evidence.Coverage.UntestedFiles)
	assert.Equal(t, 1, result.Evidence.Coverage.TotalLines)
}

func TestAReportWithoutAnyMeasuredLineChangesNothing(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["a.go"] = []int{1, 2}
	query := queryOf(t, parsecoverage.WithSources("/ws", []string{"go"}))

	result := execute(t, code, query, withoutLines("a.go"))

	assert.Zero(t, result.Evidence.Coverage.TotalLines)
	assert.Empty(t, result.Evidence.Coverage.UntestedFiles)
	assert.Empty(t, result.Evidence.Coverage.ByFile)
	assert.Empty(t, code.reads)
}

func TestAFileWhoseSummaryHasLinesIsNotAFileWithoutLines(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["s.go"] = []int{1, 2, 3}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, parsecoverage.File{Path: "s.go", TotalLines: 4, CoveredLines: 2})

	assert.Equal(t, 4, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, 2, result.Evidence.Coverage.CoveredLines)
	assert.Empty(t, result.Evidence.Coverage.UntestedFiles)
}

func TestLinesOfNoFileAreCountedWithoutALanguage(t *testing.T) {
	result := execute(t, newFakeSourceCode(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"),
		parsecoverage.File{TotalLines: 10, CoveredLines: 5})

	assert.Equal(t, 10, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, 5, result.Evidence.Coverage.CoveredLines)
	assert.Empty(t, result.Evidence.Coverage.ByLanguage)
}

func TestFilesOfAnUnknownLanguageAreReportedAsOther(t *testing.T) {
	result := execute(t, newFakeSourceCode(), mustQuery(t, []byte("TN:\n"), "lcov", "go-test"),
		parsecoverage.File{Path: "scripts/x.xyz", TotalLines: 4, CoveredLines: 2})

	assert.Equal(t, map[string][2]int{"other": {4, 2}}, languagesOf(result.Evidence.Coverage))
}

func TestWithoutAWorkspaceTheFilesWithoutLinesAreNotLookedFor(t *testing.T) {
	code := newFakeSourceCode()
	code.executable["b.go"] = []int{1}

	result := execute(t, code, mustQuery(t, []byte("TN:\n"), "lcov", "go-test"), withLines("a.go", 1), withoutLines("b.go"))

	assert.Equal(t, 1, result.Evidence.Coverage.TotalLines)
	assert.Empty(t, code.reads)
}

func TestTheTestCodeOfAFileDoesNotCount(t *testing.T) {
	code := newFakeSourceCode()
	code.testLines["src/lib.rs"] = []int{3, 4}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("src/lib.rs", 1, 0, 1, 1))

	cov := result.Evidence.Coverage
	assert.Equal(t, 2, cov.TotalLines)
	assert.Equal(t, 1, cov.CoveredLines)
	assert.Equal(t, map[int]int{1: 1, 2: 0}, result.Lines["src/lib.rs"])
	require.Len(t, cov.ByFile, 1)
	assert.Equal(t, []int{1}, cov.ByFile[0].Covered)
	assert.Equal(t, []int{2}, cov.ByFile[0].Uncovered)
}

func TestAFileThatIsOnlyTestCodeIsNeitherCountedNorListed(t *testing.T) {
	code := newFakeSourceCode()
	code.testLines["src/tests.rs"] = []int{1, 2}
	query := queryOf(t, parsecoverage.WithSources("/ws", nil))

	result := execute(t, code, query, withLines("src/lib.rs", 1, 0), withLines("src/tests.rs", 1, 1))

	cov := result.Evidence.Coverage
	assert.Equal(t, 2, cov.TotalLines)
	require.Len(t, cov.ByFile, 1)
	assert.Equal(t, "src/lib.rs", cov.ByFile[0].FilePath)
	assert.NotContains(t, result.Lines, "src/tests.rs")
}

func TestWithoutAWorkspaceTheTestCodeIsNotLookedFor(t *testing.T) {
	code := newFakeSourceCode()
	code.testLines["src/lib.rs"] = []int{2}

	result := execute(t, code, mustQuery(t, []byte("TN:\n"), "lcov", "cargo"), withLines("src/lib.rs", 1, 1))

	assert.Equal(t, 2, result.Evidence.Coverage.TotalLines)
}

func mustQuery(t *testing.T, data []byte, format, source string) parsecoverage.Query {
	t.Helper()
	query, err := parsecoverage.NewQuery(data, format, source)
	require.NoError(t, err)
	return query
}

func TestAFileOfTheBuildOutputThatTheWorkspaceHoldsCountsUnderItsName(t *testing.T) {
	code := newFakeSourceCode()
	code.held["apps/web/src/main.ts"] = true
	copied := withLines("apps/web/src/main.ts", 1, 0, 1)
	copied.FromBuildOutput = true

	result := execute(t, code, queryOf(t, parsecoverage.WithSources("/ws", nil)), copied)

	assert.Equal(t, 3, result.Evidence.Coverage.TotalLines)
	assert.Equal(t, 2, result.Evidence.Coverage.CoveredLines)
	require.Len(t, result.Evidence.Coverage.ByFile, 1)
	assert.Equal(t, "apps/web/src/main.ts", result.Evidence.Coverage.ByFile[0].FilePath)
}

func TestAFileOfTheBuildOutputThatTheWorkspaceDoesNotHoldIsGeneratedAndDoesNotCountWhateverItsName(t *testing.T) {
	code := newFakeSourceCode()
	generated := withLines("core/orders.go", 1, 1)
	generated.FromBuildOutput = true
	direct := withLines("core/a.go", 1, 0)

	result := execute(t, code, queryOf(t, parsecoverage.WithSources("/ws", nil)), generated, direct)

	assert.Equal(t, 2, result.Evidence.Coverage.TotalLines)
	require.Len(t, result.Evidence.Coverage.ByFile, 1)
	assert.Equal(t, "core/a.go", result.Evidence.Coverage.ByFile[0].FilePath)
}

func TestAFileOfTheBuildOutputIsLeftOutWithoutAWorkspace(t *testing.T) {
	code := newFakeSourceCode()
	code.held["apps/web/src/main.ts"] = true
	copied := withLines("apps/web/src/main.ts", 1)
	copied.FromBuildOutput = true
	direct := withLines("core/a.go", 1, 0)

	result := execute(t, code, queryOf(t), copied, direct)

	assert.Equal(t, 2, result.Evidence.Coverage.TotalLines)
}
