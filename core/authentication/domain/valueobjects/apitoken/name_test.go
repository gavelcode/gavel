package apitoken_test

import (
	"strings"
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
		{name: "escape sequence rejected", input: "ci\x1b[2Jbot", wantErr: true},
		{name: "newline rejected", input: "ci\nbot", wantErr: true},
		{name: "C1 control rejected", input: "ci\u009bbot", wantErr: true},
		{name: "invalid UTF-8 rejected", input: "ci\xffbot", wantErr: true},
		{name: "hundred characters kept", input: strings.Repeat("é", 100), want: strings.Repeat("é", 100)},
		{name: "more than a hundred characters rejected", input: strings.Repeat("é", 101), wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := apitoken.NewName(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				require.ErrorIs(t, err, apitoken.ErrInvalid)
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
