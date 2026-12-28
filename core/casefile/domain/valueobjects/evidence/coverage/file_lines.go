package coverage

import (
	"slices"
	"sort"
)

type FileLines struct {
	covered   []int
	uncovered []int
}

func NewFileLines(covered, uncovered []int) FileLines {
	coveredLines := distinctLines(covered)
	var missing []int
	for _, line := range distinctLines(uncovered) {
		if _, found := slices.BinarySearch(coveredLines, line); !found {
			missing = append(missing, line)
		}
	}
	return FileLines{covered: coveredLines, uncovered: missing}
}

func (l FileLines) Covered() []int { return slices.Clone(l.covered) }

func (l FileLines) Uncovered() []int { return slices.Clone(l.uncovered) }

func (l FileLines) Merge(other FileLines) FileLines {
	return NewFileLines(
		append(slices.Clone(l.covered), other.covered...),
		append(slices.Clone(l.uncovered), other.uncovered...),
	)
}

func (l FileLines) Equal(other FileLines) bool {
	return slices.Equal(l.covered, other.covered) && slices.Equal(l.uncovered, other.uncovered)
}

func distinctLines(lines []int) []int {
	sorted := slices.Clone(lines)
	sort.Ints(sorted)
	return slices.Compact(sorted)
}
