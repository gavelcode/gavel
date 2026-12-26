package apitoken_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
)

func TestDurationAcceptsFromOneToThreeHundredSixtyFiveDays(t *testing.T) {
	for _, days := range []int{1, 30, 365} {
		duration, err := apitoken.NewDuration(days)
		require.NoError(t, err, days)
		assert.Equal(t, days, duration.Days())
		assert.False(t, duration.IsNone())
	}
}

func TestDurationRefusesWhatIsNotBetweenOneAndThreeHundredSixtyFiveDays(t *testing.T) {
	for _, days := range []int{0, -1, 366, 100000} {
		_, err := apitoken.NewDuration(days)
		require.ErrorIs(t, err, apitoken.ErrInvalid, days)
	}
}

func TestNoDurationNeverEnds(t *testing.T) {
	none := apitoken.NoDuration()

	assert.True(t, none.IsNone())
	assert.True(t, none.EndsAt(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)).IsZero())
	assert.True(t, apitoken.Duration{}.IsNone(), "the zero value is no duration")
}

func TestDurationEndsThatManyDaysAfterTheStart(t *testing.T) {
	start := time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)
	duration, err := apitoken.NewDuration(10)
	require.NoError(t, err)

	assert.Equal(t, start.Add(240*time.Hour), duration.EndsAt(start))
}
