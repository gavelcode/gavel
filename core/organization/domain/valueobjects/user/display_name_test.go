package user_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

func TestNewDisplayName(t *testing.T) {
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
		{name: "line break rejected", input: "Ana\nBob", wantErr: true},
		{name: "bell rejected", input: "Ana\x07", wantErr: true},
		{name: "escape sequence rejected", input: "Ana\x1b[2J", wantErr: true},
		{name: "C1 control rejected", input: "Ana\u009bBob", wantErr: true},
		{name: "invalid UTF-8 rejected", input: "Ana\xffBob", wantErr: true},
		{name: "a hundred characters kept", input: strings.Repeat("é", 100), want: strings.Repeat("é", 100)},
		{name: "more than a hundred characters rejected", input: strings.Repeat("é", 101), wantErr: true},
		{name: "right to left override rejected", input: "Ana\u202Eslim", wantErr: true},
		{name: "isolate rejected", input: "Ana\u2067Bob", wantErr: true},
		{name: "a megabyte rejected", input: strings.Repeat("x", 900000), wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := user.NewDisplayName(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				require.ErrorIs(t, err, user.ErrInvalidUser)
				assert.True(t, got.IsZero())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.want, got.String())
			assert.False(t, got.IsZero())
		})
	}
}

func TestDisplayNameEqual(t *testing.T) {
	first, err := user.NewDisplayName("a")
	require.NoError(t, err)
	same, err := user.NewDisplayName(" a ")
	require.NoError(t, err)
	other, err := user.NewDisplayName("b")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, user.DisplayName{}.IsZero())
}

func TestReconstituteDisplayNameKeepsWhatWasStoredBeforeTheDirectionRule(t *testing.T) {
	got, err := user.ReconstituteDisplayName("Ana\u202Eslim")

	require.NoError(t, err)
	assert.Equal(t, "Ana\u202Eslim", got.String())
	_, err = user.ReconstituteDisplayName("Ana\nBob")
	require.ErrorIs(t, err, user.ErrInvalidUser)
}
