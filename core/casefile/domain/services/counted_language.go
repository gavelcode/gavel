package services

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"

func languageCounts(language coverage.Language, measured, declared []coverage.Language) bool {
	if language.IsZero() {
		return false
	}
	for _, known := range append(append([]coverage.Language{}, measured...), declared...) {
		if known.Covers(language) {
			return true
		}
	}
	return false
}
