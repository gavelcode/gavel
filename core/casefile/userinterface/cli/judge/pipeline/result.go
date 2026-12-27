package pipeline

import (
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

const (
	JudgedByLocal  = "local"
	JudgedByServer = "server"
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
	Rulings                []finalize.RulingView
	Findings               []evidencedto.Finding
	Violations             []evidencedto.Violation
	Delta                  Delta
	FirstRun               bool
	RawSARIFDocs           [][]byte
	RawLCOV                []byte
	JudgedBy               string
	ServerURL              string
	GateFrom               string
	TargetFile             string
	GateAdopted            bool
	BuildWarning           string
	CoverageWarning        string
	NoCoverageData         bool
	UnanalyzedTools        []string
	ToolFailures           []evidencedto.ToolFailure
}
