package figures

import "github.com/usegavel/gavel/core/platform/domain/percent"

type Percent = percent.Percent

func Of(part, whole int) Percent {
	return percent.Of(part, whole)
}

func Figure(value float64) Percent {
	return percent.Figure(value)
}
