package figures

import "github.com/usegavel/gavel/core/platform/domain/percent"

type Percent = percent.Percent

type Direction = percent.Direction

const (
	Steady  = percent.Steady
	Gaining = percent.Gaining
	Losing  = percent.Losing
)

func Of(part, whole int) Percent {
	return percent.Of(part, whole)
}

func Figure(value float64) Percent {
	return percent.Figure(value)
}
