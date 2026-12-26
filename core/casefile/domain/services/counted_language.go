package services

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"

func languageCounts(language coverage.Language, known []coverage.Language) bool {
	if language.IsZero() {
		return false
	}
	for _, each := range known {
		if each.Covers(language) {
			return true
		}
	}
	return false
}
