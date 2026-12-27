package changes_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
)

func TestNewStatusAcceptsTheThreeStatusesOfAFinding(t *testing.T) {
	for _, text := range []string{"new", "existing", "not_compared"} {
		status, err := changes.NewStatus(text)

		require.NoError(t, err)
		assert.Equal(t, text, status.String())
		assert.False(t, status.IsZero())
	}
}

func TestNewStatusRefusesAnythingElseAndListsTheAcceptedOnes(t *testing.T) {
	for _, text := range []string{"", "New", "fixed", " new"} {
		_, err := changes.NewStatus(text)

		require.ErrorIs(t, err, changes.ErrInvalidStatus)
		assert.Contains(t, err.Error(), "new, existing, not_compared")
	}
}

func TestStatusesAreEqualByValueAndTheZeroOneIsNone(t *testing.T) {
	first, err := changes.NewStatus("new")
	require.NoError(t, err)
	same, err := changes.NewStatus("new")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.True(t, first.Equal(changes.StatusNew))
	assert.False(t, first.Equal(changes.StatusExisting))
	assert.True(t, changes.Status{}.IsZero())
}

func TestChangesSayTheStatusOfAFingerprint(t *testing.T) {
	found, err := changes.New([]string{"added"}, 1, 0)
	require.NoError(t, err)

	assert.True(t, found.StatusOf("added").Equal(changes.StatusNew))
	assert.True(t, found.StatusOf("kept").Equal(changes.StatusExisting))
}
