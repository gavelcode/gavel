package toolexecution_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
)

func contentOfFailures(t *testing.T, failures ...toolexecution.Failure) toolexecution.Content {
	t.Helper()
	content, err := toolexecution.NewContent(failures)
	require.NoError(t, err)
	return content
}

func degraded(t *testing.T, tool, reason string) toolexecution.Failure {
	t.Helper()
	made, err := toolexecution.NewDegradedFailure(tool, reason)
	require.NoError(t, err)
	return made
}

func TestContentIsEqualToAnotherThatSaysTheSameInTheSameOrder(t *testing.T) {
	first, second := validFailure(t, "pmd", "crashed"), degraded(t, "shellcheck", "no sarif")

	assert.True(t, contentOfFailures(t, first, second).Equal(contentOfFailures(t, first, second)))
	assert.True(t, contentOfFailures(t).Equal(contentOfFailures(t)))
}

func TestContentIsNotEqualWhenAnyValueOfAFailureDiffers(t *testing.T) {
	original := contentOfFailures(t, validFailure(t, "pmd", "crashed"))

	assert.False(t, original.Equal(contentOfFailures(t, validFailure(t, "spotbugs", "crashed"))))
	assert.False(t, original.Equal(contentOfFailures(t, validFailure(t, "pmd", "timed out"))))
	assert.False(t, original.Equal(contentOfFailures(t, degraded(t, "pmd", "crashed"))))
	assert.False(t, original.Equal(contentOfFailures(t, validFailure(t, "pmd", "crashed").WithProvenance(evidence.ProvenanceBridge))))
}

func TestContentIsNotEqualWhenTheFailuresComeInAnotherOrderOrAreMoreOrFewer(t *testing.T) {
	first, second := validFailure(t, "pmd", "crashed"), validFailure(t, "spotbugs", "crashed")

	assert.False(t, contentOfFailures(t, first, second).Equal(contentOfFailures(t, second, first)))
	assert.False(t, contentOfFailures(t, first, second).Equal(contentOfFailures(t, first)))
}

func TestContentIsNotEqualToContentOfAnotherType(t *testing.T) {
	other, err := architecture.NewContent(nil)
	require.NoError(t, err)

	assert.False(t, contentOfFailures(t).Equal(other))
	assert.False(t, contentOfFailures(t).Equal(foreignContent{}))
}
