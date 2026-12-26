package services

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"

type ChangedSources interface {
	LanguageOf(file string) coverage.Language
	ExecutableLines(file string, lines []int) []int
}

func ExecutableChanges(code ChangedSources, belongsToProject func(file string) bool, changed map[string][]int, perLine map[string]map[int]int, declaredLanguages []coverage.Language) map[string][]int {
	var measured []coverage.Language
	for file := range perLine {
		if language := code.LanguageOf(file); !language.IsZero() {
			measured = append(measured, language)
		}
	}
	result := make(map[string][]int)
	for file, lines := range changed {
		if _, known := perLine[file]; known {
			result[file] = lines
			continue
		}
		if !belongsToProject(file) {
			continue
		}
		if language := code.LanguageOf(file); !languageCounts(language, measured, declaredLanguages) {
			continue
		}
		if kept := code.ExecutableLines(file, lines); len(kept) > 0 {
			result[file] = kept
		}
	}
	return result
}
