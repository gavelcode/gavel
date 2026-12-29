package valueobjects_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "plain", input: "my-service"},
		{name: "with spaces", input: "My Service"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: "   ", wantErr: true},
		{name: "accents", input: "Gestión de pagos"},
		{name: "enye", input: "Año"},
		{name: "emoji", input: "Gavel ⚖️ core"},
		{name: "joined emoji", input: "Familia 👨\u200d👩\u200d👧"},
		{name: "persian with zero width non joiner", input: "می\u200cخواهم"},
		{name: "nul rejected", input: "a\x00b", wantErr: true},
		{name: "newline rejected", input: "a\nb", wantErr: true},
		{name: "tab rejected", input: "a\tb", wantErr: true},
		{name: "control rejected", input: "a\x1bb", wantErr: true},
		{name: "not utf-8 rejected", input: "a\xffb", wantErr: true},
		{name: "two hundred characters kept", input: strings.Repeat("é", 200)},
		{name: "more than two hundred characters rejected", input: strings.Repeat("é", 201), wantErr: true},
		{name: "a hundred thousand characters rejected", input: strings.Repeat("x", 100000), wantErr: true},
		{name: "right to left override rejected", input: "core\u202Egnp.exe", wantErr: true},
		{name: "embedding rejected", input: "a\u202Ab", wantErr: true},
		{name: "isolate rejected", input: "a\u2066b\u2069", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewName(tcase.input)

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

func TestNameEqual(t *testing.T) {
	first, err := valueobjects.NewName("a")
	require.NoError(t, err)
	same, err := valueobjects.NewName("a")
	require.NoError(t, err)
	other, err := valueobjects.NewName("b")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, valueobjects.Name{}.IsZero())
}

func TestReconstituteNameKeepsWhatWasStoredBeforeTheLimits(t *testing.T) {
	for _, stored := range []string{strings.Repeat("x", 100000), "core\u202Egnp.exe"} {
		got, err := valueobjects.ReconstituteName(stored)

		require.NoError(t, err)
		assert.Equal(t, stored, got.String())
	}
	_, err := valueobjects.ReconstituteName("a\nb")
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}
