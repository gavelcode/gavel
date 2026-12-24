package evidencedto

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type Coverage struct {
	TotalLines   int
	CoveredLines int
	ByLanguage   []LanguageStats
	ByFile       []FileCoverage

	UntestedFiles []string
}

func fromDomainCoverage(content coverage.Content) Coverage {
	langs := content.ByLanguage()
	out := make([]LanguageStats, 0, len(langs))
	for _, l := range langs {
		out = append(out, LanguageStats{
			Language:     l.Language().String(),
			TotalLines:   l.TotalLines(),
			CoveredLines: l.CoveredLines(),
		})
	}
	return Coverage{
		TotalLines:   content.TotalLines(),
		CoveredLines: content.CoveredLines(),
		ByLanguage:   out,

		UntestedFiles: content.UntestedFiles(),
	}
}

func toDomainCoverage(input Coverage) (coverage.Content, error) {
	langs := make([]coverage.LanguageStats, 0, len(input.ByLanguage))
	for index, l := range input.ByLanguage {
		lang, err := language.NewLanguage(l.Language)
		if err != nil {
			return coverage.Content{}, fmt.Errorf("byLanguage[%d] language: %w", index, err)
		}
		lc, err := coverage.NewLanguageStats(lang, l.TotalLines, l.CoveredLines)
		if err != nil {
			return coverage.Content{}, fmt.Errorf("byLanguage[%d]: %w", index, err)
		}
		langs = append(langs, lc)
	}
	content, err := coverage.NewContent(input.TotalLines, input.CoveredLines, langs, coverage.Untested(input.UntestedFiles...))
	if err != nil {
		return coverage.Content{}, fmt.Errorf("coverage content: %w", err)
	}
	return content, nil
}
