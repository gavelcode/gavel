package valueobjects_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

func TestNewNumberAcceptsFromOneToWhatAnInt32Holds(t *testing.T) {
	for _, raw := range []int{1, 42, math.MaxInt32} {
		number, err := valueobjects.NewNumber(raw)
		require.NoError(t, err)
		assert.Equal(t, raw, number.Int())
		assert.Equal(t, int32(raw), number.Int32())
	}
}

func TestNewNumberRefusesTheRestAndSaysWhat(t *testing.T) {
	for _, raw := range []int{0, -1, math.MaxInt32 + 1, math.MinInt32 - 1} {
		_, err := valueobjects.NewNumber(raw)
		require.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
		assert.Contains(t, err.Error(), "number")
	}
}

func TestNumbersAreEqualByValue(t *testing.T) {
	first, err := valueobjects.NewNumber(7)
	require.NoError(t, err)
	second, err := valueobjects.NewNumber(7)
	require.NoError(t, err)
	other, err := valueobjects.NewNumber(8)
	require.NoError(t, err)
	assert.True(t, first.Equal(second))
	assert.False(t, first.Equal(other))
}
