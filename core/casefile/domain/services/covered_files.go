package services

import (
	"slices"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

var measuredByTheirToolLanguages = []string{"typescript", "javascript"}

type CoverageSources interface {
	CountsAsSource(file string) bool
	LanguageOf(file string) string
	ExecutableLinesOf(file string) []int
}

func CountedFiles(code CoverageSources, reported []coverage.File, declaredLanguages []string, lookInSources bool) []coverage.File {
	var counted, lineless []coverage.File
	measured := make(map[string]bool)
	for _, file := range reported {
		if file.Path() != "" && !code.CountsAsSource(file.Path()) {
			continue
		}
		if !file.HasLines() {
			lineless = append(lineless, file)
			continue
		}
		counted = append(counted, file)
		measured[file.Language()] = true
	}
	if len(counted) == 0 || !lookInSources {
		return counted
	}
	for _, file := range lineless {
		name := code.LanguageOf(file.Path())
		if name == "" || slices.Contains(measuredByTheirToolLanguages, name) || (!measured[name] && !slices.Contains(declaredLanguages, name)) {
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
