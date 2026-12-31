package collectevidence

import (
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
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
	Violations        []evidencedto.Violation
	BuildWarning      string
	CoverageWarning   CoverageWarning
	CoverageReason    string
	NoCoverageData    bool
	CoverageEmpty     bool
	NewCodeMeasured   bool
	Tests             TestOutcome
	FailedTests       []string
	UnanalyzedTools   []string
	ReportedTools     []string
	LabelsBySource    map[string][]string
	PackagesBySource  map[string][]string
	NotLookedAt       []finalize.NotLookedAt
	NewCodeUnmeasured bool

	NewCodeReason        string
	NewCodeBranchMissing bool
}

type RawFile struct {
	Format     string
	Source     string
	Data       []byte
	Provenance string
}

func (r Result) Reported() finalize.Reported {
	report := finalize.Reported{Tests: "not_run", NewCodeGap: r.NewCodeUnmeasured, FailedTests: r.FailedTests, NotLookedAt: r.NotLookedAt}
	switch r.Tests {
	case TestsPassed:
		report.Tests = "passed"
	case TestsFailed:
		report.Tests = "failed"
	case TestsIncomplete:
		report.Tests = "incomplete"
	case TestsNotRun:
	}
	if !r.NoCoverageData {
		return report
	}
	switch r.CoverageWarning {
	case CoverageWarningTestsFailed:
		report.CoverageGap = "tests_failed"
	case CoverageWarningNoTests:
		report.CoverageGap = "no_tests"
	case CoverageWarningNone, CoverageWarningPartial:
		report.CoverageGap = "no_data"
	}
	return report
}
