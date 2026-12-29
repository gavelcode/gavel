package evidencedto

import (
	"sort"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/platform/domain/percent"
)

type FileCoverage struct {
	FilePath  string
	Covered   []int
	Uncovered []int
}

func (f FileCoverage) CoveredLines() int { return len(f.Covered) }

func (f FileCoverage) TotalLines() int { return len(f.Covered) + len(f.Uncovered) }

func (f FileCoverage) Percent() float64 {
	return percent.Of(f.CoveredLines(), f.TotalLines()).Float()
}

func FileCoverageOf(files []coverage.File) []FileCoverage {
	out := make([]FileCoverage, 0, len(files))
	for _, file := range files {
		out = append(out, FileCoverage{FilePath: file.Path(), Covered: file.CoveredLineNumbers(), Uncovered: file.UncoveredLineNumbers()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FilePath < out[j].FilePath })
	return out
}
