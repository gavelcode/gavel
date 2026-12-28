package services

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"

type ChangedSources interface {
	ExecutableLines(file string, lines []int) []int
}

func ExecutableChanges(code ChangedSources, belongsToProject func(file string) bool, changed map[string][]int, perLine map[string]map[int]int, declaredLanguages []coverage.Language) map[string][]int {
	known := append([]coverage.Language{}, declaredLanguages...)
	measured := make(map[coverage.Language]struct{})
	for file := range perLine {
		language := coverage.NewFilePath(file).Language()
		if language.IsZero() {
			continue
		}
		if _, again := measured[language]; !again {
			measured[language] = struct{}{}
			known = append(known, language)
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
		if language := coverage.NewFilePath(file).Language(); !languageCounts(language, known) || coverage.NewFilePath(file).IsTestOrGenerated() {
			continue
		}
		if kept := code.ExecutableLines(file, lines); len(kept) > 0 {
			result[file] = kept
		}
	}
	return result
}
