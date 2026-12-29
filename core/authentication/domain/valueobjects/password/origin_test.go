package password_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

func TestTemporaryOriginMustBeChanged(t *testing.T) {
	assert.True(t, password.TemporaryOrigin().MustBeChanged())
}

func TestChosenOriginNeedsNoChange(t *testing.T) {
	assert.False(t, password.ChosenOrigin().MustBeChanged())
}

func TestOriginsDifferAndTheZeroOneSaysNothing(t *testing.T) {
	assert.False(t, password.TemporaryOrigin().Equal(password.ChosenOrigin()))
	assert.True(t, password.TemporaryOrigin().Equal(password.TemporaryOrigin()))
	assert.True(t, password.Origin{}.IsZero())
	assert.False(t, password.ChosenOrigin().IsZero())
	assert.False(t, password.TemporaryOrigin().IsZero())
}
