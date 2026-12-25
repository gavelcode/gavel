package architecture_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/license"
)

func violationWith(t *testing.T, rule, source, target, message string, opts ...architecture.ViolationOption) architecture.Violation {
	t.Helper()
	made, err := architecture.NewViolation(rule, source, target, message, opts...)
	require.NoError(t, err)
	return made
}

func contentOfViolations(t *testing.T, violations ...architecture.Violation) architecture.Content {
	t.Helper()
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	return content
}

func TestContentIsEqualToAnotherThatSaysTheSameInTheSameOrder(t *testing.T) {
	first := violationWith(t, "r", "a", "b", "a imports b", architecture.BetweenLayers("x", "y"))
	second := violationWith(t, "r", "c", "d", "c imports d")

	assert.True(t, contentOfViolations(t, first, second).Equal(contentOfViolations(t, first, second)))
	assert.True(t, contentOfViolations(t).Equal(contentOfViolations(t)))
}

func TestContentIsNotEqualWhenAnyValueOfAViolationDiffers(t *testing.T) {
	original := contentOfViolations(t, violationWith(t, "r", "a", "b", "m", architecture.BetweenLayers("x", "y")))
	others := map[string]architecture.Violation{
		"rule":    violationWith(t, "other", "a", "b", "m", architecture.BetweenLayers("x", "y")),
		"source":  violationWith(t, "r", "c", "b", "m", architecture.BetweenLayers("x", "y")),
		"target":  violationWith(t, "r", "a", "c", "m", architecture.BetweenLayers("x", "y")),
		"message": violationWith(t, "r", "a", "b", "other", architecture.BetweenLayers("x", "y")),
		"layers":  violationWith(t, "r", "a", "b", "m", architecture.BetweenLayers("x", "z")),
		"nolayer": violationWith(t, "r", "a", "b", "m"),
	}
	for name, other := range others {
		t.Run(name, func(t *testing.T) {
			assert.False(t, original.Equal(contentOfViolations(t, other)))
		})
	}
}

func TestContentIsNotEqualWhenTheViolationsComeInAnotherOrderOrAreMoreOrFewer(t *testing.T) {
	first := violationWith(t, "r", "a", "b", "m")
	second := violationWith(t, "r", "c", "d", "m")

	assert.False(t, contentOfViolations(t, first, second).Equal(contentOfViolations(t, second, first)))
	assert.False(t, contentOfViolations(t, first, second).Equal(contentOfViolations(t, first)))
}

func TestContentIsNotEqualToContentOfAnotherType(t *testing.T) {
	other, err := license.NewContent(nil)
	require.NoError(t, err)

	assert.False(t, contentOfViolations(t).Equal(other))
}
