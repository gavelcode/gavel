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
	assert.Equal(t, 0.0, percent.Of(0, 0))
	assert.Equal(t, 0.0, percent.Of(5, 0))
}

func TestOf_TwentyNineOfFiftyIsExactlyFiftyEight(t *testing.T) {
	assert.Equal(t, 58.0, percent.Of(29, 50))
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
			assert.Equal(t, want, percent.Of(part, whole), "%d of %d", part, whole)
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
		{81.3, "81.3%"},
		{57.99999999999999, "58.0%"},
		{0, "0.0%"},
		{-0.0000000001, "0.0%"},
		{100, "100.0%"},
		{99.99, "99.9%"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, percent.Text(tc.value), "%v", tc.value)
	}
}

func TestText_NeverReadsNegativeZero(t *testing.T) {
	negativeZero := 0.0
	negativeZero = -negativeZero
	assert.Equal(t, "0.0%", percent.Text(negativeZero))
}

func TestText_NeverLosesATenthOfAnyWrittenTenth(t *testing.T) {
	for tenths := 0; tenths <= 1000; tenths++ {
		written := fmt.Sprintf("%d.%d", tenths/10, tenths%10)
		value, err := strconv.ParseFloat(written, 64)
		require.NoError(t, err)
		assert.Equal(t, written+"%", percent.Text(value))
	}
}

func TestExact(t *testing.T) {
	assert.Equal(t, "80.0%", percent.Exact(80))
	assert.Equal(t, "79.95%", percent.Exact(79.95))
	assert.Equal(t, "0.0%", percent.Exact(0))
	assert.Equal(t, "58.5%", percent.Exact(58.5))
}
