package listserverruns

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/platform/application/figures"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Direction string

const (
	Improving Direction = "improving"
	Worsening Direction = "worsening"
	Steady    Direction = "steady"
)

type Trend struct {
	Runs              int
	Passed            int
	LatestCoverage    *float64
	CoverageChange    *float64
	CoverageDirection Direction
	LatestFindings    *int
	FindingsChange    *int
	FindingsDirection Direction
}

func trendOf(runs []RunView) Trend {
	if len(runs) == 0 {
		return Trend{}
	}
	newest := runs[0]
	oldest := runs[len(runs)-1]
	trend := Trend{
		Runs:              len(runs),
		LatestCoverage:    newest.CoveragePercent,
		FindingsDirection: Steady,
		CoverageDirection: Steady,
	}
	if latest, earliest, measured := measuredEnds(runs); measured {
		change := *latest - *earliest
		trend.LatestFindings = latest
		trend.FindingsChange = &change
		trend.FindingsDirection = directionOf(float64(*earliest - *latest))
	}
	for _, run := range runs {
		if run.Approved() {
			trend.Passed++
		}
	}
	if change, known := coverageOf(newest).ChangeFrom(coverageOf(oldest)); known {
		trend.CoverageChange = &change
		trend.CoverageDirection = directionOf(change)
	}
	return trend
}

func measuredEnds(runs []RunView) (latest, earliest *int, measured bool) {
	for _, run := range runs {
		if run.TotalFindings == nil {
			continue
		}
		if latest == nil {
			latest = run.TotalFindings
		}
		earliest = run.TotalFindings
	}
	return latest, earliest, latest != nil
}

func directionOf(change float64) Direction {
	switch figures.Figure(change).Direction() {
	case figures.Gaining:
		return Improving
	case figures.Losing:
		return Worsening
	}
	return Steady
}

func coverageOf(run RunView) standing.Coverage {
	if run.CoveragePercent == nil {
		return standing.Unmeasured()
	}
	measured, err := standing.NewCoverage(*run.CoveragePercent, nil)
	if err != nil {
		return standing.Unmeasured()
	}
	if run.Scope == nil {
		return measured
	}
	scope, err := projectvo.ParseScope(run.Scope.Pattern, run.Scope.Excludes)
	if err != nil {
		return measured
	}
	return measured.MeasuredOver(scope)
}
