package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestContentMeasuredSomethingOnlyWhenItHasSomeLine(t *testing.T) {
	nothing, err := coverage.NewContent(0, 0, nil)
	require.NoError(t, err)
	uncovered, err := coverage.NewContent(10, 0, nil)
	require.NoError(t, err)

	assert.False(t, nothing.Measured())
	assert.True(t, uncovered.Measured())
}

func TestContentRemembersTheFilesWithoutAnyTestSortedAndWithoutRepeats(t *testing.T) {
	content, err := coverage.NewContent(10, 5, nil, coverage.Untested("b.go", "a.go", "b.go"))

	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "b.go"}, content.UntestedFiles())
}

func TestContentWithoutUntestedFilesHasNone(t *testing.T) {
	content, err := coverage.NewContent(10, 5, nil)

	require.NoError(t, err)
	assert.Empty(t, content.UntestedFiles())
}

func TestContentUntestedFilesCannotBeChangedFromOutside(t *testing.T) {
	content, err := coverage.NewContent(10, 5, nil, coverage.Untested("a.go"))
	require.NoError(t, err)

	content.UntestedFiles()[0] = "changed.go"

	assert.Equal(t, []string{"a.go"}, content.UntestedFiles())
}

func TestMergingContentsJoinsTheirUntestedFiles(t *testing.T) {
	first, err := coverage.NewContent(10, 5, nil, coverage.Untested("b.go"))
	require.NoError(t, err)
	second, err := coverage.NewContent(4, 4, nil, coverage.Untested("a.go", "b.go"))
	require.NoError(t, err)

	merged, err := first.Merge(second)

	require.NoError(t, err)
	mergedContent, ok := merged.(coverage.Content)
	require.True(t, ok)
	assert.Equal(t, 14, mergedContent.TotalLines())
	assert.Equal(t, []string{"a.go", "b.go"}, mergedContent.UntestedFiles())
}
