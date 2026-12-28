package services

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type CoverageSources interface {
	DeclaresItselfGenerated(file string) bool
	ExecutableLinesOf(file string) []int
}

func CountedFiles(code CoverageSources, reported []coverage.File, declaredLanguages []coverage.Language) []coverage.File {
	var counted, lineless []coverage.File
	known := append([]coverage.Language{}, declaredLanguages...)
	measured := make(map[coverage.Language]struct{})
	for _, file := range reported {
		if file.Path() != "" && !countsAsSource(code, file.Path()) {
			continue
		}
		if !file.HasLines() {
			lineless = append(lineless, file)
			continue
		}
		counted = append(counted, file)
		if _, again := measured[file.Language()]; !again {
			measured[file.Language()] = struct{}{}
			known = append(known, file.Language())
		}
	}
	if len(counted) == 0 {
		return counted
	}
	for _, file := range lineless {
		name := coverage.NewFilePath(file.Path()).Language()
		if !languageCounts(name, known) {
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

func countsAsSource(code CoverageSources, path string) bool {
	return !coverage.NewFilePath(path).IsTestOrGenerated() && !code.DeclaresItselfGenerated(path)
}
