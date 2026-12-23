package collectevidence

import (
	"github.com/usegavel/gavel/core/casefile/application/classifyarch"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

type Result struct {
	Evidences         []evidencedto.Evidence
	FindingsCount     int
	ViolationsCount   int
	CovPercent        float64
	NCCPercent        float64
	CoverageByFile    []evidencedto.FileCoverage
	RawSARIF          []RawFile
	RawLCOV           []byte
	SARIFDocs         [][]byte
	Findings          []evidencedto.Finding
	Fingerprints      []string
	Violations        []evidencedto.Violation
	ArchIDs           []string
	ArchEvidence      *evidencedto.Evidence
	ArchDelta         classifyarch.Result
	BuildWarning      string
	CoverageWarning   CoverageWarning
	NoCoverageData    bool
	Tests             TestOutcome
	UnanalyzedTools   []string
	NewCodeUnmeasured bool
}

type RawFile struct {
	Format     string
	Source     string
	Data       []byte
	Provenance string
}

func (r Result) UnmeasuredCoverage() (valueobjects.CoverageGapReason, bool) {
	if !r.NoCoverageData {
		return "", false
	}
	switch r.CoverageWarning {
	case CoverageWarningTestsFailed:
		return valueobjects.CoverageTestsFailed, true
	case CoverageWarningNoTests:
		return valueobjects.CoverageNoTests, true
	case CoverageWarningNone, CoverageWarningPartial:
	}
	return valueobjects.CoverageNoData, true
}

func (r Result) UnmeasuredNewCode() (valueobjects.CoverageGapReason, bool) {
	if !r.NewCodeUnmeasured {
		return "", false
	}
	return valueobjects.CoverageNewCodeUndetermined, true
}

func (r Result) TestResult() (valueobjects.TestResult, bool) {
	switch r.Tests {
	case TestsFailed:
		return valueobjects.TestsFailed, true
	case TestsPassed:
		return valueobjects.TestsPassed, true
	case TestsIncomplete:
		return valueobjects.TestsIncomplete, true
	case TestsNotRun:
	}
	return 0, false
}
