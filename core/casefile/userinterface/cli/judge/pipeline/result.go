package pipeline

import (
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	corejudge "github.com/usegavel/gavel/core/casefile/application/judge"
)

type Result struct {
	Name                   string
	Verdict                string
	CommitSHA              string
	Branch                 string
	StartedAt              time.Time
	FindingsCount          int
	ViolationsCount        int
	CoveragePercent        float64
	CoverageSkipped        bool
	NewCodeCoveragePercent float64
	CoverageByFile         []evidencedto.FileCoverage
	PreviousCoverageByFile []evidencedto.FileCoverage
	Rulings                []corejudge.RulingView
	Findings               []evidencedto.Finding
	Violations             []evidencedto.Violation
	Delta                  Delta
	FirstRun               bool
	RawSARIFDocs           [][]byte
	RawLCOV                []byte
	ServerFailed           bool
	BuildWarning           string
	CoverageWarning        string
	NoCoverageData         bool
	UnanalyzedTools        []string
	// ToolFailures are the tools that failed or ran incomplete, each marked with its provenance.
	ToolFailures []evidencedto.ToolFailure
}
