package standing

import (
	"fmt"
	"strings"
)

type FileCoverage struct {
	path      string
	covered   []int
	uncovered []int
}

func NewFileCoverage(path string, covered, uncovered []int) (FileCoverage, error) {
	if strings.TrimSpace(path) == "" {
		return FileCoverage{}, fmt.Errorf("%w: file path must not be blank", ErrInvalidStanding)
	}
	return FileCoverage{
		path:      path,
		covered:   copyInts(covered),
		uncovered: copyInts(uncovered),
	}, nil
}

func (file FileCoverage) Path() string { return file.path }

func (file FileCoverage) Covered() []int { return copyInts(file.covered) }

func (file FileCoverage) Uncovered() []int { return copyInts(file.uncovered) }

func copyInts(source []int) []int {
	if source == nil {
		return nil
	}
	copied := make([]int, len(source))
	copy(copied, source)
	return copied
}
