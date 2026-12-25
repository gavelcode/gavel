package valueobjects_test

import (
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
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewName(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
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
