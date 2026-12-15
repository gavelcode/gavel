package collectevidence

import (
	"github.com/usegavel/gavel/core/application/casefile/classifyarch"
	"github.com/usegavel/gavel/core/application/casefile/evidencedto"
	casefile "github.com/usegavel/gavel/core/domain/casefile/model"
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
