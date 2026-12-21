package ingestcoverage

import (
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type Parsed struct {
	TotalLines   int
	CoveredLines int
	ByLanguage   []coverage.LanguageStats
	ByFile       []evidencedto.FileCoverage
}
