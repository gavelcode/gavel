package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func pattern(t *testing.T, value string) valueobjects.TargetPattern {
	t.Helper()
	parsed, err := valueobjects.NewTargetPattern(value)
	require.NoError(t, err)
	return parsed
}

func TestNewScopeKeepsPatternAndExcludesWithin(t *testing.T) {
	scope, err := valueobjects.NewScope(pattern(t, "//core/..."), []valueobjects.TargetPattern{pattern(t, "//core/gen/...")})

	require.NoError(t, err)
	assert.Equal(t, "//core/...", scope.Pattern().String())
	require.Len(t, scope.Excludes(), 1)
	assert.Equal(t, "//core/gen/...", scope.Excludes()[0].String())
}

func TestNewScopeWithoutExcludes(t *testing.T) {
	scope, err := valueobjects.NewScope(pattern(t, "//core/..."), nil)

	require.NoError(t, err)
	assert.Empty(t, scope.Excludes())
}

func TestNewScopeRejectsExcludeOutsidePattern(t *testing.T) {
	_, err := valueobjects.NewScope(pattern(t, "//core/..."), []valueobjects.TargetPattern{pattern(t, "//apps/cli/...")})

	require.Error(t, err)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Contains(t, err.Error(), `exclude "//apps/cli/..." must resolve within "//core/..."`)
}

func TestNewScopeRejectsZeroPattern(t *testing.T) {
	_, err := valueobjects.NewScope(valueobjects.TargetPattern{}, nil)

	require.Error(t, err)
	assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestNewScopeRejectsZeroExclude(t *testing.T) {
	_, err := valueobjects.NewScope(pattern(t, "//core/..."), []valueobjects.TargetPattern{{}})

	require.Error(t, err)
	assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestScopeCopiesExcludesOnTheWayIn(t *testing.T) {
	excludes := []valueobjects.TargetPattern{pattern(t, "//core/gen/...")}
	scope, err := valueobjects.NewScope(pattern(t, "//core/..."), excludes)
	require.NoError(t, err)

	excludes[0] = pattern(t, "//core/other/...")

	assert.Equal(t, "//core/gen/...", scope.Excludes()[0].String())
}

func TestScopeCopiesExcludesOnTheWayOut(t *testing.T) {
	scope, err := valueobjects.NewScope(pattern(t, "//core/..."), []valueobjects.TargetPattern{pattern(t, "//core/gen/...")})
	require.NoError(t, err)

	scope.Excludes()[0] = pattern(t, "//core/other/...")

	assert.Equal(t, "//core/gen/...", scope.Excludes()[0].String())
}

func TestScopeRetargetReturnsNewScopeAndLeavesTheOriginal(t *testing.T) {
	original, err := valueobjects.NewScope(pattern(t, "//core/..."), []valueobjects.TargetPattern{pattern(t, "//core/gen/...")})
	require.NoError(t, err)

	moved, err := original.Retarget(pattern(t, "//core/..."))
	require.NoError(t, err)
	narrower, err := original.Retarget(pattern(t, "//core/gen/..."))
	require.NoError(t, err)

	assert.Equal(t, "//core/...", moved.Pattern().String())
	assert.Equal(t, "//core/gen/...", narrower.Pattern().String())
	assert.Equal(t, "//core/...", original.Pattern().String())
}

func TestScopeRetargetRejectsPatternThatLeavesAnExcludeOutside(t *testing.T) {
	original, err := valueobjects.NewScope(pattern(t, "//core/..."), []valueobjects.TargetPattern{pattern(t, "//core/gen/...")})
	require.NoError(t, err)

	_, err = original.Retarget(pattern(t, "//apps/..."))

	require.Error(t, err)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Equal(t, "//core/...", original.Pattern().String())
}

func TestScopeRetargetRejectsZeroPattern(t *testing.T) {
	original, err := valueobjects.NewScope(pattern(t, "//core/..."), nil)
	require.NoError(t, err)

	_, err = original.Retarget(valueobjects.TargetPattern{})

	require.Error(t, err)
	assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}
