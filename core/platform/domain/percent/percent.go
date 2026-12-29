package percent

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	scale     = 100
	tenth     = 10
	tolerance = 1e-9
	precision = 1e9
)

type Percent struct {
	value float64
}

func Of(part, whole int) Percent {
	if whole == 0 {
		return Percent{}
	}
	return Percent{value: float64(part*scale) / float64(whole)}
}

func Figure(value float64) Percent {
	return Percent{value: value}
}

func (p Percent) Minus(other Percent) Percent {
	return Percent{value: math.Round((p.value-other.value)*precision) / precision}
}

func (p Percent) Float() float64 {
	return p.value
}

type Direction int

const (
	Steady Direction = iota
	Gaining
	Losing
)

func (d Direction) Arrow() string {
	switch d {
	case Gaining:
		return "↑"
	case Losing:
		return "↓"
	}
	return "="
}

func (p Percent) floored() float64 {
	magnitude := math.Abs(p.value)
	rounded := math.Floor(magnitude*tenth+tolerance) / tenth
	if p.value < 0 && rounded == 0 && magnitude > tolerance {
		rounded = 1 / float64(tenth)
	}
	if p.value < 0 {
		rounded = -rounded
	}
	if rounded == 0 {
		rounded = 0
	}
	return rounded
}

func (p Percent) Text() string {
	return fmt.Sprintf("%.1f%%", p.floored())
}

func (p Percent) Direction() Direction {
	switch floored := p.floored(); {
	case floored > 0:
		return Gaining
	case floored < 0:
		return Losing
	}
	return Steady
}

func (p Percent) Moved() string {
	return strings.TrimPrefix(p.Text(), "-")
}

func (p Percent) Signed() string {
	text := p.Text()
	if p.value > 0 && !strings.HasPrefix(text, "-") {
		return "+" + text
	}
	return text
}

func (p Percent) Exact() string {
	written := strconv.FormatFloat(p.value, 'f', -1, 64)
	if !strings.Contains(written, ".") {
		written += ".0"
	}
	return written + "%"
}
