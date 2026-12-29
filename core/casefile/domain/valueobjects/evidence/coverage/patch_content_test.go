package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestNewPatchContentFromChanges(t *testing.T) {
	tests := []struct {
		name          string
		changedLines  map[string][]int
		perLine       map[string]map[int]int
		wantCovered   int
		wantCoverable int
	}{
		{
			name:          "all changed lines covered",
			changedLines:  map[string][]int{"main.go": {10, 11, 12}},
			perLine:       map[string]map[int]int{"main.go": {10: 3, 11: 1, 12: 5}},
			wantCovered:   3,
			wantCoverable: 3,
		},
		{
			name:          "no changed lines covered",
			changedLines:  map[string][]int{"main.go": {10, 11}},
			perLine:       map[string]map[int]int{"main.go": {10: 0, 11: 0}},
			wantCovered:   0,
			wantCoverable: 2,
		},
		{
			name:          "mixed coverage",
			changedLines:  map[string][]int{"main.go": {10, 11, 12}},
			perLine:       map[string]map[int]int{"main.go": {10: 5, 11: 0, 12: 1}},
			wantCovered:   2,
			wantCoverable: 3,
		},
		{
			name:          "file not in coverage data counts as not covered",
			changedLines:  map[string][]int{"unknown.go": {1, 2, 3}},
			perLine:       map[string]map[int]int{"other.go": {1: 1}},
			wantCovered:   0,
			wantCoverable: 3,
		},
		{
			name:          "changed line not coverable",
			changedLines:  map[string][]int{"main.go": {1, 2, 3}},
			perLine:       map[string]map[int]int{"main.go": {2: 1}},
			wantCovered:   1,
			wantCoverable: 1,
		},
		{
			name:          "nil inputs",
			changedLines:  nil,
			perLine:       nil,
			wantCovered:   0,
			wantCoverable: 0,
		},
		{
			name: "multiple files",
			changedLines: map[string][]int{
				"a.go": {1, 2},
				"b.go": {5},
			},
			perLine: map[string]map[int]int{
				"a.go": {1: 1, 2: 0},
				"b.go": {5: 3},
			},
			wantCovered:   2,
			wantCoverable: 3,
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			pc, err := coverage.NewPatchContentFromChanges(tcase.changedLines, tcase.perLine)
			require.NoError(t, err)

			assert.Equal(t, tcase.wantCovered, pc.CoveredLines())
			assert.Equal(t, tcase.wantCoverable, pc.CoverableLines())
		})
	}
}

func TestNewPatchContentFromChangesNamesTheFilesTheReportDoesNotKnow(t *testing.T) {
	changed := map[string][]int{
		"b/new.go":    {1, 2},
		"a/new.go":    {5},
		"known/ok.go": {1},
	}
	perLine := map[string]map[int]int{"known/ok.go": {1: 1}}

	content, err := coverage.NewPatchContentFromChanges(changed, perLine)

	require.NoError(t, err)
	assert.Equal(t, []string{"a/new.go", "b/new.go"}, content.UnmeasuredFiles())
	assert.Equal(t, 4, content.CoverableLines())
	assert.Equal(t, 1, content.CoveredLines())
}

func TestNewPatchContentFromChangesSkipsAFileWithNoLines(t *testing.T) {
	content, err := coverage.NewPatchContentFromChanges(map[string][]int{"empty.go": {}}, map[string]map[int]int{})

	require.NoError(t, err)
	assert.Empty(t, content.UnmeasuredFiles())
	assert.Zero(t, content.CoverableLines())
}

func TestPatchContentUnmeasuredFilesAreSortedDistinctAndImmutable(t *testing.T) {
	content, err := coverage.NewPatchContent(0, 3, coverage.NotMeasured("b.go", "a.go", "b.go"))
	require.NoError(t, err)

	files := content.UnmeasuredFiles()
	files[0] = "changed"

	assert.Equal(t, []string{"a.go", "b.go"}, content.UnmeasuredFiles())
}

func TestNewPatchContentRefusesUnmeasuredFilesThatNoUncoveredLineAccountsFor(t *testing.T) {
	tests := []struct {
		name      string
		covered   int
		coverable int
		files     []string
		valid     bool
	}{
		{"every file has an uncovered line", 1, 3, []string{"a.go", "b.go"}, true},
		{"one uncovered line for one file", 0, 1, []string{"a.go"}, true},
		{"all the lines are covered", 3, 3, []string{"a.go"}, false},
		{"fewer uncovered lines than files", 2, 4, []string{"a.go", "b.go", "c.go"}, false},
		{"no lines at all", 0, 0, []string{"a.go"}, false},
		{"the same file twice counts once", 0, 1, []string{"a.go", "a.go"}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := coverage.NewPatchContent(test.covered, test.coverable, coverage.NotMeasured(test.files...))

			if test.valid {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, coverage.ErrInvalidPatchContent)
		})
	}
}

func TestPatchContentWithoutUnmeasuredFilesReportsNone(t *testing.T) {
	content, err := coverage.NewPatchContent(1, 2)
	require.NoError(t, err)

	assert.Empty(t, content.UnmeasuredFiles())
}

func TestPatchContentMergeJoinsTheUnmeasuredFiles(t *testing.T) {
	first, err := coverage.NewPatchContent(0, 2, coverage.NotMeasured("b.go", "c.go"))
	require.NoError(t, err)
	second, err := coverage.NewPatchContent(0, 4, coverage.NotMeasured("a.go", "b.go"))
	require.NoError(t, err)

	merged, err := first.Merge(second)

	require.NoError(t, err)
	patch, ok := merged.(coverage.PatchContent)
	require.True(t, ok)
	assert.Equal(t, []string{"a.go", "b.go", "c.go"}, patch.UnmeasuredFiles())
	assert.Equal(t, 6, patch.CoverableLines())
	assert.Equal(t, 0, patch.CoveredLines())
}

func TestNewPatchContentFromChangesNamesTheMeasuredFilesWhoseChangedLinesAreNotCovered(t *testing.T) {
	changed := map[string][]int{"a.go": {1, 2}, "b.go": {1}, "c.go": {1}, "gone.go": {1}}
	perLine := map[string]map[int]int{
		"a.go": {1: 1, 2: 0},
		"b.go": {1: 1},
		"c.go": {1: 0},
	}

	content, err := coverage.NewPatchContentFromChanges(changed, perLine)

	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "c.go"}, content.UncoveredFiles())
	assert.Equal(t, []string{"gone.go"}, content.UnmeasuredFiles())
}

func TestPatchContentMergeJoinsTheUncoveredFiles(t *testing.T) {
	first, err := coverage.NewPatchContent(0, 1, coverage.Uncovered("a.go"))
	require.NoError(t, err)
	second, err := coverage.NewPatchContent(0, 1, coverage.Uncovered("b.go", "a.go"))
	require.NoError(t, err)

	merged, err := first.Merge(second)

	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "b.go"}, merged.(coverage.PatchContent).UncoveredFiles())
}

func TestPatchContentIsMeasuredOnlyWhenSomeLineCanBeCovered(t *testing.T) {
	none, err := coverage.NewPatchContent(0, 0)
	require.NoError(t, err)
	some, err := coverage.NewPatchContent(0, 3)
	require.NoError(t, err)

	assert.False(t, none.Measured())
	assert.True(t, some.Measured())
}
