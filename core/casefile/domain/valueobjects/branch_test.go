package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

func TestNewBranch(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "main accepted", input: "main"},
		{name: "slashed name accepted", input: "feature/x"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: "  \t", wantErr: true},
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
			got, err := valueobjects.NewBranch(tcase.input)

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

func TestBranchEqual(t *testing.T) {
	first, err := valueobjects.NewBranch("main")
	require.NoError(t, err)
	same, err := valueobjects.NewBranch("main")
	require.NoError(t, err)
	other, err := valueobjects.NewBranch("dev")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, valueobjects.Branch{}.IsZero())
}
