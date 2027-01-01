package services

import (
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type CoverageSources interface {
	DeclaresItselfGenerated(file string) (bool, error)
	ExecutableLinesOf(file string) ([]int, error)
	TestLinesOf(file string) ([]int, error)
}

func CountedFiles(code CoverageSources, reported []coverage.File, declaredLanguages []coverage.Language) ([]coverage.File, error) {
	var counted, lineless []coverage.File
	known := append([]coverage.Language{}, declaredLanguages...)
	measured := make(map[coverage.Language]struct{})
	for _, file := range reported {
		if file.Path() != "" {
			counts, err := countsAsSource(code, file.Path())
			if err != nil {
				return nil, err
			}
			if !counts {
				continue
			}
		}
		if file.Path() != "" && len(file.Lines()) > 0 {
			withoutTests, err := withoutTestCode(code, file)
			if err != nil {
				return nil, err
			}
			if !withoutTests.HasLines() {
				continue
			}
			file = withoutTests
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
		return counted, nil
	}
	for _, file := range lineless {
		name := coverage.NewFilePath(file.Path()).Language()
		if !languageCounts(name, known) {
			continue
		}
		executable, err := code.ExecutableLinesOf(file.Path())
		if errors.Is(err, ErrSourceNotThere) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("executable lines of %s: %w", file.Path(), err)
		}
		if len(executable) == 0 {
			continue
		}
		counted = append(counted, file.WithoutCoverage(executable))
	}
	return counted, nil
}

func countsAsSource(code CoverageSources, path string) (bool, error) {
	if coverage.NewFilePath(path).IsTestOrGenerated() {
		return false, nil
	}
	generated, err := code.DeclaresItselfGenerated(path)
	if errors.Is(err, ErrSourceNotThere) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s to see whether it is generated: %w", path, err)
	}
	return !generated, nil
}

func withoutTestCode(code CoverageSources, file coverage.File) (coverage.File, error) {
	testLines, err := code.TestLinesOf(file.Path())
	if errors.Is(err, ErrSourceNotThere) {
		return file, nil
	}
	if err != nil {
		return coverage.File{}, fmt.Errorf("test code of %s: %w", file.Path(), err)
	}
	return file.WithoutLines(testLines), nil
}
