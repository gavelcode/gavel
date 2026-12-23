package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewBranch(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "plain", input: "main"},
		{name: "with slash", input: "release/1.0"},
		{name: "with dot, dash and accent", input: "feature/año-1.2_x"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "whitespace rejected", input: "  ", wantErr: true},
		{name: "inner space rejected", input: "my branch", wantErr: true},
		{name: "control character rejected", input: "main\n", wantErr: true},
		{name: "option rejected", input: "--octopus", wantErr: true},
		{name: "HEAD rejected", input: "HEAD", wantErr: true},
		{name: "revision range rejected", input: "main..other", wantErr: true},
		{name: "ancestor expression rejected", input: "main~3", wantErr: true},
		{name: "parent expression rejected", input: "main^", wantErr: true},
		{name: "reflog expression rejected", input: "main@{1}", wantErr: true},
		{name: "path expression rejected", input: "main:file", wantErr: true},
		{name: "leading slash rejected", input: "/main", wantErr: true},
		{name: "trailing slash rejected", input: "main/", wantErr: true},
		{name: "empty component rejected", input: "feature//x", wantErr: true},
		{name: "hidden component rejected", input: "feature/.x", wantErr: true},
		{name: "lock suffix rejected", input: "main.lock", wantErr: true},
		{name: "trailing dot rejected", input: "main.", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewBranch(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.input, got.String())
			assert.False(t, got.IsZero())
		})
	}
}

func TestZeroBranchIsZero(t *testing.T) {
	assert.True(t, valueobjects.Branch{}.IsZero())
}

func TestBranchEqual(t *testing.T) {
	main, err := valueobjects.NewBranch("main")
	require.NoError(t, err)
	sameMain, err := valueobjects.NewBranch("main")
	require.NoError(t, err)
	develop, err := valueobjects.NewBranch("develop")
	require.NoError(t, err)

	assert.True(t, main.Equal(sameMain))
	assert.False(t, main.Equal(develop))
}
