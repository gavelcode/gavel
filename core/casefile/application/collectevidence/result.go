package collectevidence

import (
	"github.com/usegavel/gavel/core/casefile/application/classifyarch"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefile "github.com/usegavel/gavel/core/casefile/domain/model"
)

type Result struct {
	Evidences       []evidencedto.Evidence
	FindingsCount   int
	ViolationsCount int
	CovPercent      float64
	NCCPercent      float64
	CoverageByFile  []evidencedto.FileCoverage
	RawSARIF        []RawFile
	RawLCOV         []byte
	SARIFDocs       [][]byte
	Findings        []evidencedto.Finding
	Fingerprints    []string
	Violations      []evidencedto.Violation
	ArchIDs         []string
	ArchDelta       classifyarch.Result
	BuildWarning    string
	CoverageWarning CoverageWarning
	NoCoverageData  bool
	Tests           TestOutcome
	UnanalyzedTools []string
}

type RawFile struct {
	Format string
	Source string
	Data   []byte
	// Provenance is "catalog" or "bridge"; empty means catalog.
	Provenance string
}

func (r Result) UnmeasuredCoverage() (casefile.CoverageGapReason, bool) {
	if !r.NoCoverageData {
		return "", false
	}
	switch r.CoverageWarning {
	case CoverageWarningTestsFailed:
		return casefile.CoverageTestsFailed, true
	case CoverageWarningNoTests:
		return casefile.CoverageNoTests, true
	case CoverageWarningNone, CoverageWarningPartial:
	}
	return casefile.CoverageNoData, true
}

func (r Result) TestResult() (casefile.TestResult, bool) {
	switch r.Tests {
	case TestsFailed:
		return casefile.TestsFailed, true
	case TestsPassed:
		return casefile.TestsPassed, true
	case TestsIncomplete:
		return casefile.TestsIncomplete, true
	case TestsNotRun:
	}
	return 0, false
}
