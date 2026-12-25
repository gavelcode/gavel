package services_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/services"
)

type fakeChangedSources struct {
	languages  map[string]string
	executable map[string][]int
}

func (f fakeChangedSources) LanguageOf(file string) string { return f.languages[file] }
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

	got := services.ExecutableChanges(fakeChangedSources{}, belongs(), changed, perLine)

	assert.Equal(t, map[string][]int{"a.go": {1, 2}}, got)
}

func TestExecutableChangesCountsAnUnknownFileOfTheProjectAndAMeasuredLanguage(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.go": "go", "b.go": "go"},
		executable: map[string][]int{"b.go": {3}},
	}
	changed := map[string][]int{"b.go": {3, 4}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs("b.go"), changed, perLine)

	assert.Equal(t, map[string][]int{"b.go": {3}}, got)
}

func TestExecutableChangesSkipsAnUnknownFileOutsideTheProject(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.go": "go", "b.go": "go"},
		executable: map[string][]int{"b.go": {3}},
	}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs(), map[string][]int{"b.go": {3}}, perLine)

	assert.Empty(t, got)
}

func TestExecutableChangesNeedsALanguageMeasuredInTheReport(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.go": "go", "m.py": "python", "x.xyz": ""},
		executable: map[string][]int{"m.py": {1}, "x.xyz": {1}},
	}
	changed := map[string][]int{"m.py": {1}, "x.xyz": {1}}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs("m.py", "x.xyz"), changed, perLine)

	assert.Empty(t, got)
}

func TestExecutableChangesDoesNotLeaveTypeScriptOut(t *testing.T) {
	code := fakeChangedSources{
		languages:  map[string]string{"a.ts": "typescript", "b.ts": "typescript"},
		executable: map[string][]int{"b.ts": {2}},
	}
	perLine := map[string]map[int]int{"a.ts": {1: 1}}

	got := services.ExecutableChanges(code, belongs("b.ts"), map[string][]int{"b.ts": {2}}, perLine)

	assert.Equal(t, map[string][]int{"b.ts": {2}}, got)
}

func TestExecutableChangesDropsAnUnknownFileWithNoExecutableLine(t *testing.T) {
	code := fakeChangedSources{
		languages: map[string]string{"a.go": "go", "b.go": "go"},
	}
	perLine := map[string]map[int]int{"a.go": {1: 1}}

	got := services.ExecutableChanges(code, belongs("b.go"), map[string][]int{"b.go": {3}}, perLine)

	assert.Empty(t, got)
}
