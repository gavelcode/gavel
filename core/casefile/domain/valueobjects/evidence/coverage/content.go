package coverage

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

const percentMultiplier = 100

type Content struct {
	totalLines   int
	coveredLines int
	byLanguage   []LanguageStats
	untested     []string
}

type ContentOption func(*Content)

func Untested(files ...string) ContentOption {
	return func(content *Content) {
		content.untested = distinctSorted(append(slices.Clone(content.untested), files...))
	}
}

func NewContent(totalLines, coveredLines int, byLanguage []LanguageStats, opts ...ContentOption) (Content, error) {
	if totalLines < 0 {
		return Content{}, fmt.Errorf("%w: totalLines must be >= 0", ErrInvalidContent)
	}
	if coveredLines < 0 {
		return Content{}, fmt.Errorf("%w: coveredLines must be >= 0", ErrInvalidContent)
	}
	if coveredLines > totalLines {
		return Content{}, fmt.Errorf("%w: coveredLines must be <= totalLines", ErrInvalidContent)
	}

	copied := make([]LanguageStats, len(byLanguage))
	copy(copied, byLanguage)

	content := Content{
		totalLines:   totalLines,
		coveredLines: coveredLines,
		byLanguage:   copied,
	}
	for _, opt := range opts {
		opt(&content)
	}
	return content, nil
}

func (cc Content) Type() evidence.Type {
	return evidence.TypeCoverage
}

func (cc Content) Subtype() evidence.Subtype {
	return evidence.SubtypeCoverage
}

func (cc Content) TotalLines() int {
	return cc.totalLines
}

func (cc Content) CoveredLines() int {
	return cc.coveredLines
}

func (cc Content) Measured() bool {
	return cc.totalLines > 0
}

func (cc Content) Percent() float64 {
	if cc.totalLines == 0 {
		return 0
	}
	return float64(cc.coveredLines) / float64(cc.totalLines) * percentMultiplier
}

func (cc Content) ByLanguage() []LanguageStats {
	copied := make([]LanguageStats, len(cc.byLanguage))
	copy(copied, cc.byLanguage)
	return copied
}

func (cc Content) UntestedFiles() []string {
	return slices.Clone(cc.untested)
}

func (cc Content) Merge(other evidence.Content) (evidence.Content, error) {
	otherCoverage, ok := other.(Content)
	if !ok {
		return nil, fmt.Errorf("%w: cannot merge coverage content with %T", ErrInvalidContent, other)
	}
	merged := make([]LanguageStats, 0, len(cc.byLanguage)+len(otherCoverage.byLanguage))
	merged = append(merged, cc.byLanguage...)
	merged = append(merged, otherCoverage.byLanguage...)
	return NewContent(cc.totalLines+otherCoverage.totalLines, cc.coveredLines+otherCoverage.coveredLines, merged,
		Untested(cc.untested...), Untested(otherCoverage.untested...))
}

func (cc Content) Equal(other evidence.Content) bool {
	same, ok := other.(Content)
	if !ok {
		return false
	}
	return cc.totalLines == same.totalLines && cc.coveredLines == same.coveredLines &&
		slices.Equal(cc.byLanguage, same.byLanguage) && slices.Equal(cc.untested, same.untested)
}
