package valueobjects_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

var deadlineNow = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func TestARunOpenedADayBeforeTheMomentIsAbandoned(t *testing.T) {
	deadline, err := valueobjects.NewAbandonmentDeadline(deadlineNow)
	require.NoError(t, err)

	assert.True(t, deadline.Passed(deadlineNow.Add(-24*time.Hour)))
	assert.True(t, deadline.Passed(deadlineNow.Add(-100*time.Hour)))
}

func TestARunOpenedLessThanADayBeforeTheMomentIsNotAbandoned(t *testing.T) {
	deadline, err := valueobjects.NewAbandonmentDeadline(deadlineNow)
	require.NoError(t, err)

	assert.False(t, deadline.Passed(deadlineNow.Add(-24*time.Hour+time.Second)))
	assert.False(t, deadline.Passed(deadlineNow))
}

func TestTheDeadlineSaysWhichOpeningMomentsItCovers(t *testing.T) {
	deadline, err := valueobjects.NewAbandonmentDeadline(deadlineNow)
	require.NoError(t, err)

	assert.Equal(t, deadlineNow.Add(-valueobjects.AbandonedAfter), deadline.OpenedUntil())
	assert.Equal(t, 24*time.Hour, valueobjects.AbandonedAfter)
}

func TestTheDeadlineNeedsAMoment(t *testing.T) {
	_, err := valueobjects.NewAbandonmentDeadline(time.Time{})

	require.ErrorIs(t, err, valueobjects.ErrInvalidCaseFile)
}
