package coverage

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/percent"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type LanguageStats struct {
	language     language.Language
	totalLines   int
	coveredLines int
}

func NewLanguageStats(lang language.Language, totalLines, coveredLines int) (LanguageStats, error) {
	if totalLines < 0 {
		return LanguageStats{}, fmt.Errorf("%w: total_lines must be >= 0", ErrInvalidLanguageStats)
	}
	if coveredLines < 0 {
		return LanguageStats{}, fmt.Errorf("%w: covered_lines must be >= 0", ErrInvalidLanguageStats)
	}
	if coveredLines > totalLines {
		return LanguageStats{}, fmt.Errorf("%w: covered_lines must be <= total_lines", ErrInvalidLanguageStats)
	}

	return LanguageStats{
		language:     lang,
		totalLines:   totalLines,
		coveredLines: coveredLines,
	}, nil
}

func (lc LanguageStats) Language() language.Language { return lc.language }
func (lc LanguageStats) TotalLines() int             { return lc.totalLines }
func (lc LanguageStats) CoveredLines() int           { return lc.coveredLines }

func (lc LanguageStats) Percent() float64 {
	return percent.Of(lc.coveredLines, lc.totalLines).Float()
}
