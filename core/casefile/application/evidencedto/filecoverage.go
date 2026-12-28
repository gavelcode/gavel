package evidencedto

import (
	"sort"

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

func FileCoverageFromPerLine(perLine map[string]map[int]int) []FileCoverage {
	out := make([]FileCoverage, 0, len(perLine))
	for path, lines := range perLine {
		out = append(out, fileCoverage(path, lines))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FilePath < out[j].FilePath })
	return out
}

func fileCoverage(path string, lines map[int]int) FileCoverage {
	covered := make([]int, 0, len(lines))
	uncovered := make([]int, 0)
	for line, hits := range lines {
		if line < 1 {
			continue
		}
		if hits > 0 {
			covered = append(covered, line)
			continue
		}
		uncovered = append(uncovered, line)
	}
	sort.Ints(covered)
	sort.Ints(uncovered)
	return FileCoverage{FilePath: path, Covered: covered, Uncovered: uncovered}
}
