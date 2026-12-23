package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func TestKnownViolationsListsTheIdentifiersSortedAndUnique(t *testing.T) {
	violations := standing.KnownViolations([]string{"b:x:y", "a:x:y", "b:x:y", " "})

	assert.True(t, violations.IsKnown())
	assert.Equal(t, []string{"a:x:y", "b:x:y"}, violations.IDs())
}

func TestKnownViolationsWithoutIdentifiersIsKnownAndEmpty(t *testing.T) {
	for _, ids := range [][]string{nil, {}} {
		violations := standing.KnownViolations(ids)

		assert.True(t, violations.IsKnown())
		assert.Empty(t, violations.IDs())
	}
}

func TestUnknownViolationsHasNoIdentifiers(t *testing.T) {
	violations := standing.UnknownViolations()

	assert.False(t, violations.IsKnown())
	assert.Empty(t, violations.IDs())
}

func TestTheZeroValueOfViolationsIsUnknown(t *testing.T) {
	assert.Equal(t, standing.UnknownViolations(), standing.Violations{})
	assert.False(t, standing.Violations{}.IsKnown())
}

func TestKnownEmptyAndUnknownViolationsDiffer(t *testing.T) {
	assert.NotEqual(t, standing.KnownViolations(nil), standing.UnknownViolations())
}

func TestViolationsDefensiveCopy(t *testing.T) {
	ids := []string{"b", "a"}
	violations := standing.KnownViolations(ids)

	ids[0] = "mutated"
	assert.Equal(t, []string{"a", "b"}, violations.IDs())

	read := violations.IDs()
	read[0] = "mutated"
	assert.Equal(t, []string{"a", "b"}, violations.IDs())
}
