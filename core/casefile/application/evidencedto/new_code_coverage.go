package evidencedto

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type NewCodeCoverage struct {
	CoveredLines   int
	CoverableLines int

	UnmeasuredFiles []string
	UncoveredFiles  []string
}

func fromDomainNewCodeCoverage(content coverage.PatchContent) NewCodeCoverage {
	return NewCodeCoverage{
		CoveredLines:   content.CoveredLines(),
		CoverableLines: content.CoverableLines(),

		UnmeasuredFiles: content.UnmeasuredFiles(),
		UncoveredFiles:  content.UncoveredFiles(),
	}
}

func toDomainNewCodeCoverage(in NewCodeCoverage) (coverage.PatchContent, error) {
	content, err := coverage.NewPatchContent(in.CoveredLines, in.CoverableLines, coverage.NotMeasured(in.UnmeasuredFiles...), coverage.Uncovered(in.UncoveredFiles...))
	if err != nil {
		return coverage.PatchContent{}, fmt.Errorf("new code coverage evidence: %w", err)
	}
	return content, nil
}
