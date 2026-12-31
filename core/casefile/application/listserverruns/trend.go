package listserverruns

import (
	"fmt"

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
	WithoutGate       int
	LatestCoverage    *float64
	CoverageChange    *float64
	CoverageDirection Direction
	LatestFindings    *int
	FindingsChange    *int
	FindingsDirection Direction
}

func trendOf(runs []RunView) (Trend, error) {
	if len(runs) == 0 {
		return Trend{}, nil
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
		switch {
		case !run.JudgedByGate:
			trend.WithoutGate++
		case run.Approved():
			trend.Passed++
		}
	}
	latestCoverage, err := coverageOf(newest)
	if err != nil {
		return Trend{}, err
	}
	earliestCoverage, err := coverageOf(oldest)
	if err != nil {
		return Trend{}, err
	}
	if change, known := latestCoverage.ChangeFrom(earliestCoverage); known {
		trend.CoverageChange = &change
		trend.CoverageDirection = directionOf(change)
	}
	return trend, nil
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

func coverageOf(run RunView) (standing.Coverage, error) {
	if run.CoveragePercent == nil {
		return standing.Unmeasured(), nil
	}
	measured, err := standing.NewCoverage(*run.CoveragePercent, nil)
	if err != nil {
		return standing.Coverage{}, fmt.Errorf("the coverage the server answered for run %s cannot be read: %w", run.CommitSHA, err)
	}
	if run.Scope == nil {
		return measured, nil
	}
	scope, err := projectvo.ParseScope(run.Scope.Pattern, run.Scope.Excludes)
	if err != nil {
		return standing.Coverage{}, fmt.Errorf("the scope the server answered for run %s cannot be read: %w", run.CommitSHA, err)
	}
	return measured.MeasuredOver(scope), nil
}
