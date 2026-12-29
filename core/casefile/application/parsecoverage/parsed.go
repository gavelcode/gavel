package parsecoverage

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"

type Parsed struct {
	Files []File
}

type File struct {
	Path         string
	Lines        map[int]int
	TotalLines   int
	CoveredLines int

	FromBuildOutput bool
}

func (f File) toDomain(language coverage.Language) coverage.File {
	if len(f.Lines) > 0 {
		return coverage.NewFile(f.Path, language, f.Lines)
	}
	return coverage.NewSummarizedFile(f.Path, language, f.TotalLines, f.CoveredLines)
}
