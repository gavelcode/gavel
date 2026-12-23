package tracking_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
)

func TestIdentifierResultOnlyKnowsAsAlreadyThereWhatThePreviousRunHad(t *testing.T) {
	result := tracking.ClassifyIdentifiers([]string{"kept", "added"}, []string{"kept", "gone"})

	assert.True(t, result.WasAlreadyThere("kept"))
	assert.False(t, result.WasAlreadyThere("added"))
	assert.False(t, result.WasAlreadyThere("gone"))
	assert.False(t, result.WasAlreadyThere("never seen"))
}
