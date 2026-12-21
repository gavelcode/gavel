package evidence_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func TestNewSource(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "tool name accepted", input: "golangci-lint"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: "  ", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := evidence.NewSource(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, evidence.ErrInvalidEvidence)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.input, got.String())
		})
	}
}

func TestSourceEqual(t *testing.T) {
	first, err := evidence.NewSource("a")
	require.NoError(t, err)
	same, err := evidence.NewSource("a")
	require.NoError(t, err)
	other, err := evidence.NewSource("b")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
}
