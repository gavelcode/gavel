package services

type ChangedSources interface {
	LanguageOf(file string) string
	ExecutableLines(file string, lines []int) []int
}

func ExecutableChanges(code ChangedSources, belongsToProject func(file string) bool, changed map[string][]int, perLine map[string]map[int]int, declaredLanguages []string) map[string][]int {
	measured := make(map[string]bool)
	for file := range perLine {
		if language := code.LanguageOf(file); language != "" {
			measured[language] = true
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
