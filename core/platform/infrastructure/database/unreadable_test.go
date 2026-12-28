package database_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func TestUnreadableIsAnInternalFailureThatKeepsTheCause(t *testing.T) {
	refused := failure.New("invalid user", failure.Validation)

	err := database.Unreadable("user 42", fmt.Errorf("name: %w", refused))

	assert.Equal(t, failure.Internal, failure.Of(err))
	assert.Equal(t, failure.Internal, failure.Of(fmt.Errorf("log in: %w", fmt.Errorf("find: %w", err))))
	require.ErrorIs(t, err, refused)
	require.ErrorIs(t, fmt.Errorf("outer: %w", err), refused)
	assert.EqualError(t, err, "stored user 42 cannot be read: name: invalid user")
}
