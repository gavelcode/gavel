package apitoken_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

func TestNewName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "plain", input: "Acme Corp", want: "Acme Corp"},
		{name: "surrounding whitespace trimmed", input: "  Acme Corp \t", want: "Acme Corp"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: " \t ", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := apitoken.NewName(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, apitoken.ErrInvalid)
				assert.True(t, got.IsZero())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.want, got.String())
			assert.False(t, got.IsZero())
		})
	}
}

func TestNameEqual(t *testing.T) {
	first, err := apitoken.NewName("a")
	require.NoError(t, err)
	same, err := apitoken.NewName(" a ")
	require.NoError(t, err)
	other, err := apitoken.NewName("b")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, apitoken.Name{}.IsZero())
}
