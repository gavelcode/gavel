package valueobjects_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

func TestNewTitle(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "plain", input: "Add login endpoint", want: "Add login endpoint"},
		{name: "trimmed", input: "  Fix it \t", want: "Fix it"},
		{name: "emoji with a joiner", input: "Family 👨‍👩‍👧 day", want: "Family 👨‍👩‍👧 day"},
		{name: "accents", input: "Ñandú año", want: "Ñandú año"},
		{name: "exactly the longest", input: strings.Repeat("ñ", valueobjects.MaxTitleLength), want: strings.Repeat("ñ", valueobjects.MaxTitleLength)},
		{name: "one over the longest", input: strings.Repeat("x", valueobjects.MaxTitleLength+1), wantErr: true},
		{name: "empty", input: "", wantErr: true},
		{name: "blank", input: " \u00a0\t ", wantErr: true},
		{name: "new line inside", input: "two\nlines", wantErr: true},
		{name: "escape inside", input: "red\x1b[31m", wantErr: true},
		{name: "c1 control inside", input: "ne\u0085xt", wantErr: true},
		{name: "invalid utf-8", input: "bad\xff", wantErr: true},
		{name: "a megabyte", input: strings.Repeat("a", 1<<20), wantErr: true},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewTitle(tcase.input)
			if tcase.wantErr {
				require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
				assert.Contains(t, err.Error(), "title")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.want, got.String())
		})
	}
}

func TestNewPetitionerMayBeUnknown(t *testing.T) {
	for _, raw := range []string{"", "   ", "\t"} {
		got, err := valueobjects.NewPetitioner(raw)
		require.NoError(t, err)
		assert.True(t, got.IsZero())
		assert.Empty(t, got.String())
	}
}

func TestNewPetitioner(t *testing.T) {
	got, err := valueobjects.NewPetitioner("  alice ")
	require.NoError(t, err)
	assert.Equal(t, "alice", got.String())
	assert.False(t, got.IsZero())

	_, err = valueobjects.NewPetitioner(strings.Repeat("a", valueobjects.MaxPetitionerLength+1))
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	_, err = valueobjects.NewPetitioner("ali\nce")
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	_, err = valueobjects.NewPetitioner("bad\xff")
	require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	_, err = valueobjects.NewPetitioner(strings.Repeat("a", valueobjects.MaxPetitionerLength))
	require.NoError(t, err)
}

func TestNewCommit(t *testing.T) {
	got, err := valueobjects.NewCommit("abc123")
	require.NoError(t, err)
	assert.Equal(t, "abc123", got.String())

	for _, raw := range []string{"", "  ", "abc\n", "a b", strings.Repeat("a", valueobjects.MaxCommitLength+1)} {
		_, err = valueobjects.NewCommit(raw)
		require.ErrorIs(t, err, valueobjects.ErrInvalidPleading, "%q", raw)
	}
}
