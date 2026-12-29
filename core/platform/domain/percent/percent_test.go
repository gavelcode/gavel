package percent_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/percent"
)

func TestOf_ZeroWholeIsZero(t *testing.T) {
	assert.Equal(t, 0.0, percent.Of(0, 0).Float())
	assert.Equal(t, 0.0, percent.Of(5, 0).Float())
}

func TestOf_TwentyNineOfFiftyIsExactlyFiftyEight(t *testing.T) {
	assert.Equal(t, 58.0, percent.Of(29, 50).Float())
}

func TestOf_IsTheFloatWrittenAsTheExactQuotient(t *testing.T) {
	for whole := 1; whole <= 100; whole++ {
		for tenths := 0; tenths <= 1000; tenths++ {
			if (tenths*whole)%1000 != 0 {
				continue
			}
			part := tenths * whole / 1000
			want, err := strconv.ParseFloat(fmt.Sprintf("%d.%d", tenths/10, tenths%10), 64)
			require.NoError(t, err)
			assert.Equal(t, want, percent.Of(part, whole).Float(), "%d of %d", part, whole)
		}
	}
}

func TestText(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{79.96, "79.9%"},
		{80, "80.0%"},
		{-0.04, "-0.1%"},
		{-1.11, "-1.1%"},
		{-1.19, "-1.1%"},
		{1.19, "1.1%"},
		{-0.19, "-0.1%"},
		{81.3, "81.3%"},
		{57.99999999999999, "58.0%"},
		{0, "0.0%"},
		{-0.0000000001, "0.0%"},
		{100, "100.0%"},
		{99.99, "99.9%"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, percent.Figure(tc.value).Text(), "%v", tc.value)
	}
}

func TestText_NeverReadsNegativeZero(t *testing.T) {
	negativeZero := 0.0
	negativeZero = -negativeZero
	assert.Equal(t, "0.0%", percent.Figure(negativeZero).Text())
}

func TestText_NeverLosesATenthOfAnyWrittenTenth(t *testing.T) {
	for tenths := 0; tenths <= 1000; tenths++ {
		written := fmt.Sprintf("%d.%d", tenths/10, tenths%10)
		value, err := strconv.ParseFloat(written, 64)
		require.NoError(t, err)
		assert.Equal(t, written+"%", percent.Figure(value).Text())
	}
}

func TestExact(t *testing.T) {
	assert.Equal(t, "80.0%", percent.Figure(80).Exact())
	assert.Equal(t, "79.95%", percent.Figure(79.95).Exact())
	assert.Equal(t, "0.0%", percent.Figure(0).Exact())
	assert.Equal(t, "58.5%", percent.Figure(58.5).Exact())
}

func TestMinusIsTheDifferenceSomebodyWouldWrite(t *testing.T) {
	assert.Equal(t, 0.1, percent.Figure(81.3).Minus(percent.Figure(81.2)).Float())
	assert.Equal(t, -0.1, percent.Figure(81.2).Minus(percent.Figure(81.3)).Float())
	assert.Equal(t, 0.0, percent.Of(1, 3).Minus(percent.Of(2, 6)).Float())
	assert.Equal(t, "-0.1%", percent.Of(799, 1000).Minus(percent.Figure(80)).Text())
}

func TestMinus_ALossIsRoundedLikeAGainOfTheSameSize(t *testing.T) {
	loss := percent.Figure(45.64).Minus(percent.Figure(46.75))
	gain := percent.Figure(46.75).Minus(percent.Figure(45.64))

	assert.Equal(t, "-1.1%", loss.Text())
	assert.Equal(t, "1.1%", gain.Moved())
	assert.Equal(t, gain.Moved(), loss.Moved())
}

func TestMinusKeepsASmallLossNegative(t *testing.T) {
	assert.Negative(t, percent.Of(799999, 1000000).Minus(percent.Figure(80)).Float())
}

func TestSignedWritesThePlusOfAGainAndNothingForNoChange(t *testing.T) {
	assert.Equal(t, "+1.5%", percent.Figure(1.5).Signed())
	assert.Equal(t, "-1.5%", percent.Figure(-1.5).Signed())
	assert.Equal(t, "0.0%", percent.Figure(0).Signed())
}

func TestDirection_IsWhatTheTextOfTheChangeSays(t *testing.T) {
	cases := []struct {
		value float64
		want  percent.Direction
	}{
		{-0.004, percent.Losing},
		{-0.04, percent.Losing},
		{0.004, percent.Steady},
		{0, percent.Steady},
		{-0.0000000001, percent.Steady},
		{0.1, percent.Gaining},
		{-5, percent.Losing},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, percent.Figure(tc.value).Direction(), "%v reads %s", tc.value, percent.Figure(tc.value).Signed())
	}
}

func TestMoved_IsTheTextOfTheChangeWithoutItsSign(t *testing.T) {
	assert.Equal(t, "0.1%", percent.Figure(-0.004).Moved())
	assert.Equal(t, "5.0%", percent.Figure(5).Moved())
	assert.Equal(t, "0.0%", percent.Figure(0).Moved())
}

func TestDirection_SaysWhichWayTheNumberWent(t *testing.T) {
	assert.Equal(t, "↑", percent.Gaining.Arrow())
	assert.Equal(t, "↓", percent.Losing.Arrow())
	assert.Equal(t, "=", percent.Steady.Arrow())
}
