package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

func TestRunBranchAcceptsTheNameARunWasRecordedUnderEvenWhenItIsNotABranchOfTheProject(t *testing.T) {
	for _, name := range []string{"feature", "HEAD", "release/1.0", "añadir", "refs/pull/5/merge"} {
		t.Run(name, func(t *testing.T) {
			branch, err := valueobjects.NewRunBranch(name)

			require.NoError(t, err)
			assert.Equal(t, name, branch.String())
		})
	}
}

func TestRunBranchRefusesWhatIsNotPrintableText(t *testing.T) {
	for name, value := range map[string]string{"empty": "", "blank": "  ", "control": "fea\nture", "zero width": "a\u200bb"} {
		t.Run(name, func(t *testing.T) {
			_, err := valueobjects.NewRunBranch(value)

			require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
		})
	}
}

func TestRunBranchesAreEqualByTheirText(t *testing.T) {
	one, err := valueobjects.NewRunBranch("HEAD")
	require.NoError(t, err)
	other, err := valueobjects.NewRunBranch("HEAD")
	require.NoError(t, err)

	assert.True(t, one.Equal(other))
	assert.True(t, valueobjects.RunBranch{}.IsZero())
}
