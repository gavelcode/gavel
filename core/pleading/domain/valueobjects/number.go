package valueobjects

import (
	"fmt"
	"math"
)

type Number struct {
	value int32
}

func NewNumber(value int) (Number, error) {
	if value < 1 || value > math.MaxInt32 {
		return Number{}, fmt.Errorf("%w: number must be from 1 to %d, got %d", ErrInvalidPleading, math.MaxInt32, value)
	}
	return Number{value: int32(value)}, nil
}

func (number Number) Int() int { return int(number.value) }

func (number Number) Int32() int32 { return number.value }

func (number Number) IsZero() bool { return number.value == 0 }

func (number Number) Equal(other Number) bool { return number.value == other.value }
