package evidencedto

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type NewCodeCoverage struct {
	CoveredLines   int
	CoverableLines int

	UnmeasuredFiles []string
}

func fromDomainNewCodeCoverage(c coverage.PatchContent) NewCodeCoverage {
	return NewCodeCoverage{
		CoveredLines:   c.CoveredLines(),
		CoverableLines: c.CoverableLines(),

		UnmeasuredFiles: c.UnmeasuredFiles(),
	}
}

func toDomainNewCodeCoverage(in NewCodeCoverage) (coverage.PatchContent, error) {
	content, err := coverage.NewPatchContent(in.CoveredLines, in.CoverableLines, coverage.NotMeasured(in.UnmeasuredFiles...))
	if err != nil {
		return coverage.PatchContent{}, fmt.Errorf("new code coverage evidence: %w", err)
	}
	return content, nil
}
