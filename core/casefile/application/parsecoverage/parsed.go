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
}

func (f File) HasLines() bool {
	return len(f.Lines) > 0 || f.TotalLines > 0
}

func (f File) toDomain(language string) coverage.File {
	if len(f.Lines) > 0 {
		return coverage.NewFile(f.Path, language, f.Lines)
	}
	return coverage.NewSummarizedFile(f.Path, language, f.TotalLines, f.CoveredLines)
}
