package submit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

func TestToFileCoverageEmptyReturnsNil(t *testing.T) {
	assert.Nil(t, toFileCoverage(nil))
}

func TestToFileCoverageConvertsValidDTOs(t *testing.T) {
	dtos := []evidencedto.FileCoverage{
		{FilePath: "pkg/a.go", Covered: []int{1, 2}, Uncovered: []int{3}},
		{FilePath: "pkg/b.go", Covered: []int{1}, Uncovered: []int{2, 3}},
	}

	got := toFileCoverage(dtos)

	assert.Len(t, got, 2)
}

func TestToFileCoverageSkipsInvalidEntries(t *testing.T) {
	dtos := []evidencedto.FileCoverage{
		{FilePath: "", Covered: []int{1}, Uncovered: []int{2}},
		{FilePath: "valid.go", Covered: []int{1}, Uncovered: []int{2}},
	}

	got := toFileCoverage(dtos)

	assert.Len(t, got, 1)
	assert.Equal(t, "valid.go", got[0].Path())
}
