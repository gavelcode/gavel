package user_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestNewOtherAdministrators(t *testing.T) {
	none, err := user.NewOtherAdministrators(0)
	require.NoError(t, err)
	assert.True(t, none.None())
	assert.Equal(t, 0, none.Count())

	some, err := user.NewOtherAdministrators(2)
	require.NoError(t, err)
	assert.False(t, some.None())
	assert.Equal(t, 2, some.Count())
}

func TestNewOtherAdministratorsRefusesANegativeCount(t *testing.T) {
	_, err := user.NewOtherAdministrators(-1)

	require.ErrorIs(t, err, user.ErrInvalidUser)
}
