package coverage

import (
	"fmt"
	"slices"
	"sort"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/platform/domain/percent"
)

type PatchContent struct {
	coveredLines    int
	coverableLines  int
	unmeasuredFiles []string
	uncoveredFiles  []string
}

type PatchOption func(*PatchContent)

func NotMeasured(files ...string) PatchOption {
	return func(content *PatchContent) {
		content.unmeasuredFiles = distinctSorted(append(slices.Clone(content.unmeasuredFiles), files...))
	}
}

func Uncovered(files ...string) PatchOption {
	return func(content *PatchContent) {
		content.uncoveredFiles = distinctSorted(append(slices.Clone(content.uncoveredFiles), files...))
	}
}

func distinctSorted(files []string) []string {
	if len(files) == 0 {
		return nil
	}
	sorted := slices.Clone(files)
	sort.Strings(sorted)
	return slices.Compact(sorted)
}

func NewPatchContent(coveredLines, coverableLines int, opts ...PatchOption) (PatchContent, error) {
	if coveredLines < 0 {
		return PatchContent{}, fmt.Errorf("%w: covered_lines must be >= 0", ErrInvalidPatchContent)
	}
	if coverableLines < 0 {
		return PatchContent{}, fmt.Errorf("%w: coverable_lines must be >= 0", ErrInvalidPatchContent)
	}
	if coveredLines > coverableLines {
		return PatchContent{}, fmt.Errorf("%w: covered_lines must be <= coverable_lines", ErrInvalidPatchContent)
	}
	content := PatchContent{
		coveredLines:   coveredLines,
		coverableLines: coverableLines,
	}
	for _, opt := range opts {
		opt(&content)
	}
	if coverableLines-coveredLines < len(content.unmeasuredFiles) {
		return PatchContent{}, fmt.Errorf("%w: %d files were not measured but only %d lines are uncovered",
			ErrInvalidPatchContent, len(content.unmeasuredFiles), coverableLines-coveredLines)
	}
	return content, nil
}

func NewPatchContentFromChanges(changedLines map[string][]int, perLineCoverage map[string]map[int]int) (PatchContent, error) {
	var covered, coverable int
	var unmeasured, uncovered []string
	for file, lines := range changedLines {
		if len(lines) == 0 {
			continue
		}
		fileCov, exists := perLineCoverage[file]
		if !exists {
			coverable += len(lines)
			unmeasured = append(unmeasured, file)
			continue
		}
		missed := false
		for _, lineNum := range lines {
			hitCount, isCoverable := fileCov[lineNum]
			if !isCoverable {
				continue
			}
			coverable++
			if hitCount > 0 {
				covered++
			} else {
				missed = true
			}
		}
		if missed {
			uncovered = append(uncovered, file)
		}
	}
	return NewPatchContent(covered, coverable, NotMeasured(unmeasured...), Uncovered(uncovered...))
}

func (c PatchContent) Type() evidence.Type {
	return evidence.TypeCoverage
}

func (c PatchContent) Subtype() evidence.Subtype {
	return evidence.SubtypeNewCodeCoverage
}

func (c PatchContent) CoveredLines() int {
	return c.coveredLines
}

func (c PatchContent) CoverableLines() int {
	return c.coverableLines
}

func (c PatchContent) UnmeasuredFiles() []string {
	return slices.Clone(c.unmeasuredFiles)
}

func (c PatchContent) UncoveredFiles() []string {
	return slices.Clone(c.uncoveredFiles)
}

func (c PatchContent) Measured() bool {
	return c.coverableLines > 0
}

func (c PatchContent) Percent() float64 {
	return percent.Of(c.coveredLines, c.coverableLines).Float()
}

func (c PatchContent) Merge(other evidence.Content) (evidence.Content, error) {
	incoming, ok := other.(PatchContent)
	if !ok {
		return nil, fmt.Errorf("%w: cannot merge patch content with %T", ErrInvalidPatchContent, other)
	}
	return NewPatchContent(
		c.coveredLines+incoming.coveredLines,
		c.coverableLines+incoming.coverableLines,
		NotMeasured(c.unmeasuredFiles...),
		NotMeasured(incoming.unmeasuredFiles...),
		Uncovered(c.uncoveredFiles...),
		Uncovered(incoming.uncoveredFiles...),
	)
}

func (c PatchContent) Equal(other evidence.Content) bool {
	same, ok := other.(PatchContent)
	if !ok {
		return false
	}
	return c.coveredLines == same.coveredLines && c.coverableLines == same.coverableLines &&
		slices.Equal(c.unmeasuredFiles, same.unmeasuredFiles) && slices.Equal(c.uncoveredFiles, same.uncoveredFiles)
}
