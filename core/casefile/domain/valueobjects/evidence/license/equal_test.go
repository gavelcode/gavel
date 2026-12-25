package license_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
)

func contentOfDependencies(t *testing.T, names ...[3]string) license.Content {
	t.Helper()
	dependencies := make([]license.Dependency, 0, len(names))
	for _, parts := range names {
		dependency, err := license.NewDependency(parts[0], parts[1], parts[2])
		require.NoError(t, err)
		dependencies = append(dependencies, dependency)
	}
	content, err := license.NewContent(dependencies)
	require.NoError(t, err)
	return content
}

func TestContentIsEqualToAnotherThatSaysTheSameInTheSameOrder(t *testing.T) {
	first, second := [3]string{"a", "1", "MIT"}, [3]string{"b", "2", "BSD"}

	assert.True(t, contentOfDependencies(t, first, second).Equal(contentOfDependencies(t, first, second)))
	assert.True(t, contentOfDependencies(t).Equal(contentOfDependencies(t)))
}

func TestContentIsNotEqualWhenAnyValueOfADependencyDiffers(t *testing.T) {
	original := contentOfDependencies(t, [3]string{"a", "1", "MIT"})

	assert.False(t, original.Equal(contentOfDependencies(t, [3]string{"b", "1", "MIT"})))
	assert.False(t, original.Equal(contentOfDependencies(t, [3]string{"a", "2", "MIT"})))
	assert.False(t, original.Equal(contentOfDependencies(t, [3]string{"a", "1", "GPL"})))
}

func TestContentIsNotEqualWhenTheDependenciesComeInAnotherOrderOrAreMoreOrFewer(t *testing.T) {
	first, second := [3]string{"a", "1", "MIT"}, [3]string{"b", "2", "BSD"}

	assert.False(t, contentOfDependencies(t, first, second).Equal(contentOfDependencies(t, second, first)))
	assert.False(t, contentOfDependencies(t, first, second).Equal(contentOfDependencies(t, first)))
}

func TestContentIsNotEqualToContentOfAnotherType(t *testing.T) {
	other, err := architecture.NewContent(nil)
	require.NoError(t, err)

	assert.False(t, contentOfDependencies(t).Equal(other))
}
