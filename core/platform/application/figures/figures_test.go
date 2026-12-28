package figures_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/platform/application/figures"
)

func TestOf_IsTheExactQuotient(t *testing.T) {
	assert.Equal(t, 58.0, figures.Of(29, 50).Float())
	assert.Equal(t, 0.0, figures.Of(3, 0).Float())
}

func TestText_RoundsDownToATenth(t *testing.T) {
	assert.Equal(t, "66.6%", figures.Of(2, 3).Text())
	assert.Equal(t, "90.9%", figures.Figure(90.99).Text())
	assert.Equal(t, "0.0%", figures.Of(0, 0).Text())
}

func TestExact_IsWrittenWithoutRounding(t *testing.T) {
	assert.Equal(t, "58.0%", figures.Of(29, 50).Exact())
}

func TestMinus_IsTheDifferenceWithoutFloatNoise(t *testing.T) {
	assert.Equal(t, 0.3, figures.Figure(0.8).Minus(figures.Figure(0.5)).Float())
}
