package password_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/password"
)

const validArgon2Hash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"

func TestNewPasswordHash(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "valid argon2id", value: validArgon2Hash},
		{name: "empty rejected", value: "", wantErr: true},
		{name: "whitespace rejected", value: "   ", wantErr: true},
		{name: "plaintext rejected", value: "hunter2", wantErr: true},
		{name: "bcrypt rejected", value: "$2a$12$abcdefghijklmnopqrstuvwxyz0123456789ABCDEF", wantErr: true},
		{name: "wrong algorithm rejected", value: "$argon2d$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA", wantErr: true},
		{name: "missing parts rejected", value: "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA", wantErr: true},
		{name: "leading text rejected", value: "garbage$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA", wantErr: true},
		{name: "without salt rejected", value: "$argon2id$v=19$m=65536,t=3,p=4$$aGFzaA", wantErr: true},
		{name: "without key rejected", value: "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$", wantErr: true},
		{name: "salt that is not base64 rejected", value: "$argon2id$v=19$m=65536,t=3,p=4$!!!$aGFzaA", wantErr: true},
		{name: "key that is not base64 rejected", value: "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$!!!", wantErr: true},
		{name: "zero memory rejected", value: "$argon2id$v=19$m=0,t=3,p=4$c2FsdA$aGFzaA", wantErr: true},
		{name: "zero time rejected", value: "$argon2id$v=19$m=65536,t=0,p=4$c2FsdA$aGFzaA", wantErr: true},
		{name: "zero parallelism rejected", value: "$argon2id$v=19$m=65536,t=3,p=0$c2FsdA$aGFzaA", wantErr: true},
		{name: "parameters that are not numbers rejected", value: "$argon2id$v=19$m=x,t=y,p=z$c2FsdA$aGFzaA", wantErr: true},
		{name: "version that is not a number rejected", value: "$argon2id$v=x$m=65536,t=3,p=4$c2FsdA$aGFzaA", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			hash, err := password.NewPasswordHash(tcase.value)
			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, password.ErrInvalid)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.value, hash.String())
		})
	}
}

func TestPasswordHashEqual(t *testing.T) {
	a, err := password.NewPasswordHash(validArgon2Hash)
	require.NoError(t, err)
	b, err := password.NewPasswordHash(validArgon2Hash)
	require.NoError(t, err)
	assert.True(t, a.Equal(b))
}
