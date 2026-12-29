package valueobjects_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewKey(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "hyphenated", input: "my-service"},
		{name: "single character", input: "a"},
		{name: "digits", input: "svc2"},
		{name: "maximum length", input: strings.Repeat("a", 64)},
		{name: "too long rejected", input: strings.Repeat("a", 65), wantErr: true},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "uppercase rejected", input: "My-Service", wantErr: true},
		{name: "spaces rejected", input: "my service", wantErr: true},
		{name: "leading hyphen rejected", input: "-my-service", wantErr: true},
		{name: "trailing hyphen rejected", input: "my-service-", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewKey(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
				assert.True(t, got.IsZero())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.input, got.String())
			assert.False(t, got.IsZero())
		})
	}
}

func TestKeyEqual(t *testing.T) {
	first, err := valueobjects.NewKey("a")
	require.NoError(t, err)
	same, err := valueobjects.NewKey("a")
	require.NoError(t, err)
	other, err := valueobjects.NewKey("b")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, valueobjects.Key{}.IsZero())
}
