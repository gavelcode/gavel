package measurenewcode_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type fakeSourceCode struct {
	executable map[string][]int
	owners     map[string]string
	unreadable map[string]error
}

func (f fakeSourceCode) PackageOf(_, file string) (string, bool) {
	dir, known := f.owners[file]
	return dir, known
}

func (f fakeSourceCode) ExecutableLines(_, file string, lines []int) ([]int, error) {
	if f.unreadable[file] != nil {
		return nil, f.unreadable[file]
	}
	if f.executable == nil {
		return lines, nil
	}
	return f.executable[file], nil
}

func scopeOf(tb testing.TB, pattern string, excludes ...string) targetscope.Scope {
	tb.Helper()
	parsed := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		parsed = append(parsed, projecttest.TargetPattern(tb, exclude))
	}
	return targetscope.New(projecttest.TargetPattern(tb, pattern), parsed)
}

func execute(t *testing.T, lines map[string]map[int]int, code fakeSourceCode, changed map[string][]int) measurenewcode.Result {
	t.Helper()
	handler := measurenewcode.NewHandler(code)
	query, err := measurenewcode.NewQuery(lines, changed, scopeOf(t, "//core/...", "//core/gen/..."), "/work", nil)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)
	return result
}

func TestExecute_ComputesPatchCoverage(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1, 2: 1, 3: 0, 4: 1}}

	result := execute(t, lines, fakeSourceCode{}, map[string][]int{"core/a/main.go": {1, 2, 3, 4}})

	assert.Equal(t, "new_code_coverage", result.Evidence.Subtype)
	assert.Equal(t, "gavel", result.Evidence.Source)
	require.NotNil(t, result.Evidence.NewCodeCoverage)
	assert.Equal(t, 3, result.Evidence.NewCodeCoverage.CoveredLines)
	assert.Equal(t, 4, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Empty(t, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
	assert.InDelta(t, 75.0, result.Percent, 0.1)
}

func TestExecute_ChangedLinesThatTheReportLeavesOutOfAKnownFileDoNotCount(t *testing.T) {
	lines := map[string]map[int]int{"core/a/lib.rs": {1: 0, 2: 1}}

	result := execute(t, lines, fakeSourceCode{}, map[string][]int{"core/a/lib.rs": {1, 2, 3, 4, 5}})

	assert.Equal(t, 1, result.Evidence.NewCodeCoverage.CoveredLines)
	assert.Equal(t, 2, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Equal(t, []string{"core/a/lib.rs"}, result.Evidence.NewCodeCoverage.UncoveredFiles)
	assert.Empty(t, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestExecute_ANewFileTheReportDoesNotKnowCountsAsNotCovered(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}
	changed := map[string][]int{"core/b/refund.go": {1, 2, 3, 4}}

	result := execute(t, lines, fakeSourceCode{}, changed)

	assert.Equal(t, 0, result.Evidence.NewCodeCoverage.CoveredLines)
	assert.Equal(t, 4, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Equal(t, []string{"core/b/refund.go"}, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
	assert.Equal(t, 0.0, result.Percent)
}

func TestExecute_FilesOfOtherProjectsDoNotCount(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}

	result := execute(t, lines, fakeSourceCode{}, map[string][]int{"apps/cli/main.go": {1, 2}, "core/gen/api.go": {1}})

	assert.Zero(t, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Empty(t, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestExecute_LanguagesTheReportDoesNotMeasureDoNotCount(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}

	result := execute(t, lines, fakeSourceCode{}, map[string][]int{"core/a/tool.py": {1, 2}, "core/a/run.sh": {1}})

	assert.Zero(t, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Empty(t, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestExecute_OnlyTheExecutableLinesOfAnUnmeasuredFileCount(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}
	code := fakeSourceCode{executable: map[string][]int{"core/b/refund.go": {10, 12}, "core/b/errors.go": nil}}

	result := execute(t, lines, code, map[string][]int{"core/b/refund.go": {9, 10, 11, 12}, "core/b/errors.go": {1, 2, 3}})

	assert.Equal(t, 2, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Equal(t, []string{"core/b/refund.go"}, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestExecute_AChangedFileThatCannotBeReadFailsTheMeasure(t *testing.T) {
	cause := errors.New("permission denied")
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}
	code := fakeSourceCode{unreadable: map[string]error{"core/b/refund.go": cause}}
	query, err := measurenewcode.NewQuery(lines, map[string][]int{"core/b/refund.go": {9, 10}}, scopeOf(t, "//core/...", "//core/gen/..."), "/work", nil)
	require.NoError(t, err)

	_, err = measurenewcode.NewHandler(code).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
}

func TestExecute_AChangedFileThatIsNotThereIsNotMeasured(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}
	code := fakeSourceCode{unreadable: map[string]error{"core/b/refund.go": services.ErrSourceNotThere}}

	result := execute(t, lines, code, map[string][]int{"core/b/refund.go": {9, 10}})

	assert.Zero(t, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Empty(t, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestExecute_AChangeThatTouchesNoExecutableCodePasses(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}

	result := execute(t, lines, fakeSourceCode{executable: map[string][]int{}}, map[string][]int{"core/b/types.go": {1, 2, 3}})

	assert.Zero(t, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Zero(t, result.Percent)
}

func TestExecute_AFileTheReportKnowsIsJudgedByItsLinesWhateverTheHeuristicsSay(t *testing.T) {
	lines := map[string]map[int]int{
		"apps/cli/main.go":    {1: 1, 2: 0},
		"core/a/run.py":       {1: 0},
		"core/a/a_test.go":    {1: 0},
		"core/gen/api.gen.go": {1: 0},
	}
	code := fakeSourceCode{executable: map[string][]int{}}

	result := execute(t, lines, code, map[string][]int{
		"apps/cli/main.go":    {1, 2},
		"core/a/run.py":       {1},
		"core/a/a_test.go":    {1},
		"core/gen/api.gen.go": {1},
	})

	assert.Equal(t, 5, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Equal(t, 1, result.Evidence.NewCodeCoverage.CoveredLines)
	assert.Empty(t, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestExecute_TheOwnerOfAnExactTargetDecidesWhichMissingFilesCount(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}
	code := fakeSourceCode{owners: map[string]string{"core/a/sub/x.go": "core/a", "core/a/z/y.go": "core/a/z"}}
	handler := measurenewcode.NewHandler(code)
	query, err := measurenewcode.NewQuery(lines, map[string][]int{"core/a/sub/x.go": {1}, "core/a/z/y.go": {1}}, scopeOf(t, "//core/a:a"), "/work", nil)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"core/a/sub/x.go"}, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestNewQuery_NothingRead(t *testing.T) {
	_, err := measurenewcode.NewQuery(nil, map[string][]int{"f": {1}}, scopeOf(t, "//core/...", "//core/gen/..."), "/work", nil)
	assert.ErrorIs(t, err, measurenewcode.ErrInvalidQuery)
}

func TestNewQuery_EmptyChangedLines(t *testing.T) {
	_, err := measurenewcode.NewQuery(map[string]map[int]int{}, nil, scopeOf(t, "//core/...", "//core/gen/..."), "/work", nil)
	assert.ErrorIs(t, err, measurenewcode.ErrInvalidQuery)
}

func TestExecute_ADeclaredLanguageThatNothingMeasuredCountsItsChangedLinesAsNotCovered(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}
	handler := measurenewcode.NewHandler(fakeSourceCode{owners: map[string]string{"core/a/m.py": "core/a"}})
	query, err := measurenewcode.NewQuery(lines, map[string][]int{"core/a/m.py": {1, 2}}, scopeOf(t, "//core/...", "//core/gen/..."), "/work", []string{"go", "python"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 2, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Equal(t, 0, result.Evidence.NewCodeCoverage.CoveredLines)
	assert.Equal(t, []string{"core/a/m.py"}, result.Evidence.NewCodeCoverage.UnmeasuredFiles)
}

func TestExecute_ALanguageNeitherMeasuredNorDeclaredIsNotCounted(t *testing.T) {
	lines := map[string]map[int]int{"core/a/main.go": {1: 1}}
	handler := measurenewcode.NewHandler(fakeSourceCode{owners: map[string]string{"core/a/m.py": "core/a"}})
	query, err := measurenewcode.NewQuery(lines, map[string][]int{"core/a/m.py": {1, 2}}, scopeOf(t, "//core/...", "//core/gen/..."), "/work", []string{"go"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 0, result.Evidence.NewCodeCoverage.CoverableLines)
}
