package collectevidence

import (
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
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
