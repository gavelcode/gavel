package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewTargetPattern(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "recursive pattern", input: "//foo/bar/..."},
		{name: "workspace wide pattern", input: "//..."},
		{name: "explicit target", input: "//foo/bar:mylib"},
		{name: "all target", input: "//foo/bar:all"},
		{name: "shorthand package", input: "//foo/bar"},
		{name: "underscore and dot", input: "//third_party/com.example/..."},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: "   ", wantErr: true},
		{name: "without double slash rejected", input: "foo/...", wantErr: true},
		{name: "bare double slash rejected", input: "//", wantErr: true},
		{name: "with spaces rejected", input: "// foo/...", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewTargetPattern(tcase.input)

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

func TestTargetPatternEqual(t *testing.T) {
	first, err := valueobjects.NewTargetPattern("//a/...")
	require.NoError(t, err)
	same, err := valueobjects.NewTargetPattern("//a/...")
	require.NoError(t, err)
	other, err := valueobjects.NewTargetPattern("//b/...")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, valueobjects.TargetPattern{}.IsZero())
}

func TestWholeRepositoryIsAValidPatternOfTheWholeRepository(t *testing.T) {
	whole := valueobjects.WholeRepository()

	assert.Equal(t, "//...", whole.String())
	parsed, err := valueobjects.NewTargetPattern(whole.String())
	require.NoError(t, err)
	assert.True(t, parsed.Equal(whole))
}
