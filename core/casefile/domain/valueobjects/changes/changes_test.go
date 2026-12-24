package changes_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func findingWith(t *testing.T, fingerprint string) finding.Finding {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	found, err := finding.NewFinding("tool", "rule", finding.SeverityError, "file.go", 1, "message", id)
	require.NoError(t, err)
	return found
}

func TestNewKeepsTheDistinctNewFingerprintsInOrder(t *testing.T) {
	found, err := changes.New([]string{"b", "a", "b"}, 2, 1)

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, found.NewFingerprints())
	assert.Equal(t, 2, found.NewCount())
	assert.Equal(t, 2, found.ExistingCount())
	assert.Equal(t, 1, found.ResolvedCount())
}

func TestNewRefusesNegativeCountsAndEmptyFingerprints(t *testing.T) {
	_, err := changes.New(nil, -1, 0)
	require.ErrorIs(t, err, changes.ErrInvalidChanges)

	_, err = changes.New(nil, 0, -1)
	require.ErrorIs(t, err, changes.ErrInvalidChanges)

	_, err = changes.New([]string{" "}, 0, 0)
	require.ErrorIs(t, err, changes.ErrInvalidChanges)
}

func TestIsNewTellsWhatTheRunAdded(t *testing.T) {
	found, err := changes.New([]string{"added"}, 1, 0)
	require.NoError(t, err)

	assert.True(t, found.IsNew("added"))
	assert.False(t, found.IsNew("kept"))
}

func TestNewFingerprintsAreACopy(t *testing.T) {
	found, err := changes.New([]string{"added"}, 0, 0)
	require.NoError(t, err)

	found.NewFingerprints()[0] = "changed"

	assert.Equal(t, []string{"added"}, found.NewFingerprints())
}

func TestFoundByComparingARunWithItsReference(t *testing.T) {
	reference := standing.New(standing.KnownFindings([]string{"kept", "gone"}), standing.UnknownViolations(), standing.Unmeasured())
	current := standing.New(standing.KnownFindings([]string{"kept", "added"}), standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(reference, current, []finding.Finding{findingWith(t, "kept"), findingWith(t, "added")})

	found, err := changes.Found(compared)
	require.NoError(t, err)

	assert.Equal(t, []string{"added"}, found.NewFingerprints())
	assert.Equal(t, 1, found.ExistingCount())
	assert.Equal(t, 1, found.ResolvedCount())
}

func TestFoundWhenTheRunSubmittedNoFindingsFindsNothing(t *testing.T) {
	reference := standing.New(standing.KnownFindings([]string{"kept"}), standing.UnknownViolations(), standing.Unmeasured())
	current := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(reference, current, nil)

	found, err := changes.Found(compared)
	require.NoError(t, err)

	assert.Zero(t, found.NewCount())
	assert.Zero(t, found.ExistingCount())
	assert.Zero(t, found.ResolvedCount())
}
