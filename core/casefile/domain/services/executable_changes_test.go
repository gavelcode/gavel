package services_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type fakeChangedSources struct {
	languages  map[string]string
	executable map[string][]int
}

func (f fakeChangedSources) LanguageOf(file string) coverage.Language {
	return coverage.NewLanguage(f.languages[file])
}
func (f fakeChangedSources) ExecutableLines(file string, lines []int) []int {
	return f.executable[file]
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

	got := services.ExecutableChanges(fakeChangedSources{}, belongs(), changed, perLine, nil)

	assert.Equal(t, map[string][]int{"a.go": {1, 2}}, got)
}

func TestExecutableChangesCountsAnUnknownFileOfTheProjectAndAMeasuredLanguage(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.go": "go", "b.go": "go"},
		executable: map[string][]int{"b.go": {3}},
	}
	changed := map[string][]int{"b.go": {3, 4}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs("b.go"), changed, perLine, nil)

	assert.Equal(t, map[string][]int{"b.go": {3}}, got)
}

func TestExecutableChangesSkipsAnUnknownFileOutsideTheProject(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.go": "go", "b.go": "go"},
		executable: map[string][]int{"b.go": {3}},
	}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs(), map[string][]int{"b.go": {3}}, perLine, nil)

	assert.Empty(t, got)
}

func TestExecutableChangesNeedsALanguageMeasuredInTheReport(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.go": "go", "m.py": "python", "x.xyz": ""},
		executable: map[string][]int{"m.py": {1}, "x.xyz": {1}},
	}
	changed := map[string][]int{"m.py": {1}, "x.xyz": {1}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs("m.py", "x.xyz"), changed, perLine, nil)

	assert.Empty(t, got)
}

func TestExecutableChangesDoesNotLeaveTypeScriptOut(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.ts": "typescript", "b.ts": "typescript"},
		executable: map[string][]int{"b.ts": {2}},
	}
	perLine := map[string]map[int]int{"a.ts": {1: 1}}

	got := services.ExecutableChanges(code, belongs("b.ts"), map[string][]int{"b.ts": {2}}, perLine, nil)

	assert.Equal(t, map[string][]int{"b.ts": {2}}, got)
}

func TestExecutableChangesDropsAnUnknownFileWithNoExecutableLine(t *testing.T) {
	code := fakeChangedSources{
		languages: map[string]string{"a.go": "go", "b.go": "go"},
	}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs("b.go"), map[string][]int{"b.go": {3}}, perLine, nil)

	assert.Empty(t, got)
}

func TestExecutableChangesCountsADeclaredLanguageThatNothingMeasured(t *testing.T) {
	for language, file := range map[string]string{"typescript": "web/b.ts", "python": "app/m.py"} {
		t.Run(language, func(t *testing.T) {
			code := fakeChangedSources{
				languages:  map[string]string{"a.rs": "rust", file: language},
				executable: map[string][]int{file: {2}},
			}
			perLine := map[string]map[int]int{"a.rs": {1: 1}}

			got := services.ExecutableChanges(code, belongs(file), map[string][]int{file: {2}}, perLine, coverage.LanguagesOf([]string{"rust", language}))

			assert.Equal(t, map[string][]int{file: {2}}, got)
		})
	}
}

func TestExecutableChangesCountsJavaScriptWhenTypeScriptIsDeclared(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.rs": "rust", "web/pay.js": "javascript"},
		executable: map[string][]int{"web/pay.js": {2}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := services.ExecutableChanges(code, belongs("web/pay.js"), map[string][]int{"web/pay.js": {2}}, perLine, coverage.LanguagesOf([]string{"typescript"}))

	assert.Equal(t, map[string][]int{"web/pay.js": {2}}, got)
}

func TestExecutableChangesDoesNotCountTypeScriptWhenJavaScriptIsDeclared(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.rs": "rust", "web/b.ts": "typescript"},
		executable: map[string][]int{"web/b.ts": {2}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := services.ExecutableChanges(code, belongs("web/b.ts"), map[string][]int{"web/b.ts": {2}}, perLine, coverage.LanguagesOf([]string{"javascript"}))

	assert.Empty(t, got)
}

func TestExecutableChangesStillSkipsALanguageNeitherMeasuredNorDeclared(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.rs": "rust", "m.py": "python"},
		executable: map[string][]int{"m.py": {1}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := services.ExecutableChanges(code, belongs("m.py"), map[string][]int{"m.py": {1}}, perLine, coverage.LanguagesOf([]string{"rust"}))

	assert.Empty(t, got)
}

func TestExecutableChangesNeverCountsAFileWithoutALanguage(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.rs": "rust"},
		executable: map[string][]int{"x.xyz": {1}},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := services.ExecutableChanges(code, belongs("x.xyz"), map[string][]int{"x.xyz": {1}}, perLine, coverage.LanguagesOf([]string{""}))

	assert.Empty(t, got)
}

func TestExecutableChangesAddsNothingForAConfigurationFileWithoutExecutableLines(t *testing.T) {
	code := fakeChangedSources{
		languages: map[string]string{"a.rs": "rust", "web/eslint.config.js": "javascript"},
	}
	perLine := map[string]map[int]int{"a.rs": {1: 1}}

	got := services.ExecutableChanges(code, belongs("web/eslint.config.js"), map[string][]int{"web/eslint.config.js": {1, 2}}, perLine, coverage.LanguagesOf([]string{"typescript"}))

	assert.Empty(t, got)
}
