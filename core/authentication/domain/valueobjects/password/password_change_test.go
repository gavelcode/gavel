package password_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

func TestNewPasswordChangeRefusesANewPasswordEqualToTheCurrentOne(t *testing.T) {
	same, err := password.NewPassword("current-password")
	require.NoError(t, err)
	other, err := password.NewPassword("another-password")
	require.NoError(t, err)

	_, err = password.NewPasswordChange("current-password", same)
	require.ErrorIs(t, err, password.ErrInvalid)

	change, err := password.NewPasswordChange("current-password", other)
	require.NoError(t, err)
	assert.Equal(t, "current-password", change.Current())
	assert.Equal(t, "another-password", change.New().Reveal())
}

func TestNewPasswordChangeRefusesMissingPasswords(t *testing.T) {
	filled, err := password.NewPassword("current-password")
	require.NoError(t, err)

	_, err = password.NewPasswordChange("", filled)
	require.ErrorIs(t, err, password.ErrInvalid)
	_, err = password.NewPasswordChange("current-password", password.Password{})
	require.ErrorIs(t, err, password.ErrInvalid)
}
