package services

import "slices"

func languageCounts(language string, measured map[string]bool, declared []string) bool {
	if language == "" {
		return false
	}
	if measured[language] || slices.Contains(declared, language) {
		return true
	}
	return language == "javascript" && slices.Contains(declared, "typescript")
}
