package finalize_test

import (
	"strings"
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

const aCaseFile = "33333333-3333-3333-3333-333333333333"

func TestNewCommandAcceptsWhatTheRunDidNotLookAt(t *testing.T) {
	_, err := finalize.NewCommand(testTenant.String(), aCaseFile, finalize.Reported{Tests: "not_run", NotLookedAt: []finalize.NotLookedAt{
		{Source: "golangci-lint", Place: "leftout/skipped.go"},
		{Source: "archtest (go)", Place: "arch/domain/a"},
	}})

	require.NoError(t, err)
}

func TestNewCommandRejectsWhatTheRunDidNotLookAtThatIsNotAnOrigin(t *testing.T) {
	cases := map[string]struct {
		given []finalize.NotLookedAt
		said  string
	}{
		"an empty source":   {[]finalize.NotLookedAt{{Source: " ", Place: "a.go"}}, "source"},
		"an empty place":    {[]finalize.NotLookedAt{{Source: "golangci-lint", Place: ""}}, "place"},
		"a place too long":  {[]finalize.NotLookedAt{{Source: "golangci-lint", Place: strings.Repeat("a", finalize.MaxNotLookedAtBytes+1)}}, "at most"},
		"a source too long": {[]finalize.NotLookedAt{{Source: strings.Repeat("a", finalize.MaxNotLookedAtBytes+1), Place: "a.go"}}, "at most"},
	}
	for name, given := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := finalize.NewCommand(testTenant.String(), aCaseFile, finalize.Reported{Tests: "not_run", NotLookedAt: given.given})

			require.ErrorIs(t, err, finalize.ErrInvalidCommand)
			assert.Contains(t, err.Error(), "not_looked_at")
			assert.Contains(t, err.Error(), given.said)
		})
	}
}

func TestNewCommandOfALocalRunAcceptsAsManyPlacesAsThereAre(t *testing.T) {
	many := make([]finalize.NotLookedAt, 3*finalize.MaxNotLookedAt)
	for index := range many {
		many[index] = finalize.NotLookedAt{Source: "golangci-lint", Place: "a.go"}
	}

	_, err := finalize.NewCommand(testTenant.String(), aCaseFile, finalize.Reported{Tests: "not_run", NotLookedAt: many})

	require.NoError(t, err)
}
