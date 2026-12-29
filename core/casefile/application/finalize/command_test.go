package finalize_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

func TestNewCommandRejectsEmptyCaseFileID(t *testing.T) {
	_, err := finalize.NewCommand(testTenant.String(), "", finalize.Reported{Tests: "not_run"})
	assert.ErrorIs(t, err, finalize.ErrInvalidCommand)
}

func TestNewCommandNamesATestsValueItDoesNotKnow(t *testing.T) {
	for _, tests := range []string{"", "green"} {
		_, err := finalize.NewCommand(testTenant.String(), "33333333-3333-3333-3333-333333333333", finalize.Reported{Tests: tests})

		require.ErrorIs(t, err, finalize.ErrUnknownTests)
		require.ErrorIs(t, err, finalize.ErrInvalidCommand)
		assert.Contains(t, err.Error(), "tests must be one of passed, failed, incomplete, not_run")
	}
}

func TestNewCommandDoesNotCallAnUnknownCoverageGapATestsProblem(t *testing.T) {
	_, err := finalize.NewCommand(testTenant.String(), "33333333-3333-3333-3333-333333333333", finalize.Reported{Tests: "passed", CoverageGap: "sunspots"})

	require.ErrorIs(t, err, finalize.ErrInvalidCommand)
	assert.NotErrorIs(t, err, finalize.ErrUnknownTests)
}
