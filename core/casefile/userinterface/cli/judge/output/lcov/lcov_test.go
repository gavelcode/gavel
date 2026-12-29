package lcov_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/lcov"
)

func TestOfWritesWhatGavelCountedIncludingTheFilesNoTestRan(t *testing.T) {
	files := []evidencedto.FileCoverage{
		{FilePath: "core/a.go", Covered: []int{1, 3}, Uncovered: []int{2}},
		{FilePath: "core/untested.go", Uncovered: []int{1, 2, 3}},
	}

	got := string(lcov.Of(files))

	assert.Equal(t, "SF:core/a.go\nDA:1,1\nDA:2,0\nDA:3,1\nLF:3\nLH:2\nend_of_record\n"+
		"SF:core/untested.go\nDA:1,0\nDA:2,0\nDA:3,0\nLF:3\nLH:0\nend_of_record\n", got)
}

func TestOfMergesAFileThatSeveralProjectsCounted(t *testing.T) {
	files := []evidencedto.FileCoverage{
		{FilePath: "a.go", Covered: []int{1}, Uncovered: []int{2}},
		{FilePath: "a.go", Covered: []int{2}, Uncovered: []int{1, 3}},
	}

	got := string(lcov.Of(files))

	assert.Equal(t, "SF:a.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n", got)
}

func TestOfWithoutFilesIsEmpty(t *testing.T) {
	assert.Empty(t, lcov.Of(nil))
}
