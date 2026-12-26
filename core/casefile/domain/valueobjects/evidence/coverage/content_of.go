package coverage

import (
	"fmt"
	"sort"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type languageTotals struct {
	total   int
	covered int
}

func NewContentOf(files ...File) (Content, error) {
	total, covered := 0, 0
	perLanguage := make(map[string]*languageTotals)
	var untested []string
	for _, file := range files {
		total += file.TotalLines()
		covered += file.CoveredLines()
		if file.NotRunByAnyTest() {
			untested = append(untested, file.Path())
		}
		if file.Language().IsZero() {
			continue
		}
		name := file.Language().String()
		if perLanguage[name] == nil {
			perLanguage[name] = &languageTotals{}
		}
		perLanguage[name].total += file.TotalLines()
		perLanguage[name].covered += file.CoveredLines()
	}

	names := make([]string, 0, len(perLanguage))
	for name := range perLanguage {
		names = append(names, name)
	}
	sort.Strings(names)
	byLanguage := make([]LanguageStats, 0, len(names))
	for _, name := range names {
		lang, err := language.NewLanguage(name)
		if err != nil {
			return Content{}, fmt.Errorf("language %q: %w", name, err)
		}
		stats, err := NewLanguageStats(lang, perLanguage[name].total, perLanguage[name].covered)
		if err != nil {
			return Content{}, fmt.Errorf("language %q: %w", name, err)
		}
		byLanguage = append(byLanguage, stats)
	}
	return NewContent(total, covered, byLanguage, Untested(untested...))
}
