package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

func TestNewCommitSHA(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "hex sha accepted", input: "abc123"},
		{name: "free form value accepted", input: "HEAD"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: "   ", wantErr: true},
		{name: "HEAD accepted", input: "HEAD"},
		{name: "merge ref accepted", input: "123/merge"},
		{name: "accents accepted", input: "ramaañá/café"},
		{name: "inner space accepted", input: "my branch"},
		{name: "line break rejected", input: "main\nevil", wantErr: true},
		{name: "carriage return rejected", input: "main\r", wantErr: true},
		{name: "tab rejected", input: "ma\tin", wantErr: true},
		{name: "escape rejected", input: "main\x1b[31m", wantErr: true},
		{name: "nul rejected", input: "main\x00", wantErr: true},
		{name: "delete rejected", input: "main\x7f", wantErr: true},
		{name: "bidirectional mark rejected", input: "main\u202e", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewCommitSHA(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, valueobjects.ErrInvalidCaseFile)
				assert.True(t, got.IsZero())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.input, got.String())
			assert.False(t, got.IsZero())
		})
	}
}

func TestCommitSHAEqual(t *testing.T) {
	first, err := valueobjects.NewCommitSHA("abc")
	require.NoError(t, err)
	same, err := valueobjects.NewCommitSHA("abc")
	require.NoError(t, err)
	other, err := valueobjects.NewCommitSHA("def")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, valueobjects.CommitSHA{}.IsZero())
}
