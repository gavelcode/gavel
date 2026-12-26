package services

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type CoverageSources interface {
	CountsAsSource(file string) bool
	LanguageOf(file string) coverage.Language
	ExecutableLinesOf(file string) []int
}

func CountedFiles(code CoverageSources, reported []coverage.File, declaredLanguages []coverage.Language) []coverage.File {
	var counted, lineless []coverage.File
	var measured []coverage.Language
	for _, file := range reported {
		if file.Path() != "" && !code.CountsAsSource(file.Path()) {
			continue
		}
		if !file.HasLines() {
			lineless = append(lineless, file)
			continue
		}
		counted = append(counted, file)
		measured = append(measured, file.Language())
	}
	if len(counted) == 0 {
		return counted
	}
	for _, file := range lineless {
		name := code.LanguageOf(file.Path())
		if !languageCounts(name, measured, declaredLanguages) {
			continue
		}
		executable := code.ExecutableLinesOf(file.Path())
		if len(executable) == 0 {
			continue
		}
		counted = append(counted, file.WithoutCoverage(executable))
	}
	return counted
}
