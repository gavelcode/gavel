package user_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestNewPasswordChange(t *testing.T) {
	tests := []struct {
		name     string
		required bool
		want     user.PasswordChange
	}{
		{name: "required", required: true, want: user.PasswordChangeRequired},
		{name: "not required", required: false, want: user.PasswordChangeNotRequired},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got := user.NewPasswordChange(tcase.required)

			assert.True(t, got.Equal(tcase.want))
			assert.Equal(t, tcase.required, got.IsRequired())
		})
	}
}

func TestPasswordChangeZeroValueIsNotRequired(t *testing.T) {
	assert.False(t, user.PasswordChange{}.IsRequired())
	assert.True(t, user.PasswordChange{}.Equal(user.PasswordChangeNotRequired))
	assert.False(t, user.PasswordChangeRequired.Equal(user.PasswordChangeNotRequired))
}
