package services_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type fakeChangedSources struct {
	executable map[string][]int
	unreadable map[string]error
}

func (f fakeChangedSources) ExecutableLines(file string, _ []int) ([]int, error) {
	return f.executable[file], f.unreadable[file]
}

func executableChanges(t *testing.T, code services.ChangedSources, belongsToProject func(string) bool, changed map[string][]int, perLine map[string]map[int]int, declared []coverage.Language) map[string][]int {
	t.Helper()
	got, err := services.ExecutableChanges(code, belongsToProject, changed, perLine, declared)
	require.NoError(t, err)
	return got
}

func belongs(files ...string) func(string) bool {
	return func(file string) bool {
		for _, candidate := range files {
			if candidate == file {
				return true
			}
		}
		return false
	}
}

func TestExecutableChangesJudgesAKnownFileByItsLinesWhateverTheScope(t *testing.T) {
	changed := map[string][]int{"a.go": {1, 2}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := executableChanges(t, fakeChangedSources{}, belongs(), changed, perLine, nil)

	assert.Equal(t, map[string][]int{"a.go": {1, 2}}, got)
}

func TestExecutableChangesCountsAnUnknownFileOfTheProjectAndAMeasuredLanguage(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"b.go": {3}},
	}
	changed := map[string][]int{"b.go": {3, 4}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := executableChanges(t, code, belongs("b.go"), changed, perLine, nil)

	assert.Equal(t, map[string][]int{"b.go": {3}}, got)
}

func TestExecutableChangesSkipsAnUnknownFileOutsideTheProject(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"b.go": {3}},
	}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := executableChanges(t, code, belongs(), map[string][]int{"b.go": {3}}, perLine, nil)

	assert.Empty(t, got)
}

func TestExecutableChangesNeedsALanguageMeasuredInTheReport(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"m.py": {1}, "x.xyz": {1}},
	}
	changed := map[string][]int{"m.py": {1}, "x.xyz": {1}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := executableChanges(t, code, belongs("m.py", "x.xyz"), changed, perLine, nil)

	assert.Empty(t, got)
}

func TestExecutableChangesDoesNotLeaveTypeScriptOut(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"b.ts": {2}},
	}
	perLine := map[string]map[int]int{"a.ts": {1: 1}}

	got := executableChanges(t, code, belongs("b.ts"), map[string][]int{"b.ts": {2}}, perLine, nil)

	assert.Equal(t, map[string][]int{"b.ts": {2}}, got)
}

func TestExecutableChangesNeverAsksForTheLinesOfATestOrGeneratedPath(t *testing.T) {
	code := fakeChangedSources{executable: map[string][]int{"a_test.go": {1}, "api.gen.go": {1}, "b.go": {1}}}
	perLine := map[string]map[int]int{"c.go": {1: 1}}
	changed := map[string][]int{"a_test.go": {1}, "api.gen.go": {1}, "b.go": {1}}

	got := executableChanges(t, code, belongs("a_test.go", "api.gen.go", "b.go"), changed, perLine, nil)

	assert.Equal(t, map[string][]int{"b.go": {1}}, got)
}

func TestExecutableChangesDropsAnUnknownFileWithNoExecutableLine(t *testing.T) {
	code := fakeChangedSources{}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := executableChanges(t, code, belongs("b.go"), map[string][]int{"b.go": {3}}, perLine, nil)

	assert.Empty(t, got)
}

func TestExecutableChangesCountsADeclaredLanguageThatNothingMeasured(t *testing.T) {
	for language, file := range map[string]string{"typescript": "web/b.ts", "python": "app/m.py"} {
		t.Run(language, func(t *testing.T) {
			code := fakeChangedSources{
				executable: map[string][]int{file: {2}},
			}
			perLine := map[string]map[int]int{"a.rs": {1: 1}}

			got := executableChanges(t, code, belongs(file), map[string][]int{file: {2}}, perLine, coverage.LanguagesOf([]string{"rust", language}))

			assert.Equal(t, map[string][]int{file: {2}}, got)
		})
	}
}

func TestExecutableChangesCountsJavaScriptWhenTypeScriptIsDeclared(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"web/pay.js": {2}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := executableChanges(t, code, belongs("web/pay.js"), map[string][]int{"web/pay.js": {2}}, perLine, coverage.LanguagesOf([]string{"typescript"}))

	assert.Equal(t, map[string][]int{"web/pay.js": {2}}, got)
}

func TestExecutableChangesDoesNotCountTypeScriptWhenJavaScriptIsDeclared(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"web/b.ts": {2}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := executableChanges(t, code, belongs("web/b.ts"), map[string][]int{"web/b.ts": {2}}, perLine, coverage.LanguagesOf([]string{"javascript"}))

	assert.Empty(t, got)
}

func TestExecutableChangesStillSkipsALanguageNeitherMeasuredNorDeclared(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"m.py": {1}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := executableChanges(t, code, belongs("m.py"), map[string][]int{"m.py": {1}}, perLine, coverage.LanguagesOf([]string{"rust"}))

	assert.Empty(t, got)
}

func TestExecutableChangesNeverCountsAFileWithoutALanguage(t *testing.T) {
	code := fakeChangedSources{
		executable: map[string][]int{"x.xyz": {1}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := executableChanges(t, code, belongs("x.xyz"), map[string][]int{"x.xyz": {1}}, perLine, coverage.LanguagesOf([]string{""}))

	assert.Empty(t, got)
}

func TestExecutableChangesAddsNothingForAConfigurationFileWithoutExecutableLines(t *testing.T) {
	code := fakeChangedSources{}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := executableChanges(t, code, belongs("web/eslint.config.js"), map[string][]int{"web/eslint.config.js": {1, 2}}, perLine, coverage.LanguagesOf([]string{"typescript"}))

	assert.Empty(t, got)
}

func TestExecutableChangesTakesAFileThatIsNotThereAsOneWithoutExecutableChanges(t *testing.T) {
	code := fakeChangedSources{unreadable: map[string]error{"b.go": services.ErrSourceNotThere}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got, err := services.ExecutableChanges(code, belongs("b.go"), map[string][]int{"b.go": {3}}, perLine, nil)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestExecutableChangesFailsWhenAChangedFileCannotBeRead(t *testing.T) {
	cause := errors.New("permission denied")
	code := fakeChangedSources{unreadable: map[string]error{"b.go": cause}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	_, err := services.ExecutableChanges(code, belongs("b.go"), map[string][]int{"b.go": {3}}, perLine, nil)

	require.ErrorIs(t, err, cause)
}
