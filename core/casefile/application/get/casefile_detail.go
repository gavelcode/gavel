package get

import (
	"time"

	"github.com/usegavel/gavel/core/casefile/application/runscope"
)

type CaseFileDetail struct {
	ID               string
	ProjectID        string
	ProjectKey       string
	CommitSHA        string
	Branch           string
	StartedAt        time.Time
	VerdictOutcome   string
	TotalFindings    *int
	NewFindings      int
	ExistingFindings int
	ResolvedFindings int
	CoveragePercent  *float64
	Absolute         bool
	Incomplete       bool
	JudgedByGate     bool
	CreatedAt        time.Time
	Scope            *runscope.Scope
	Evidences        []EvidenceSummary
	Rulings          []RulingView
}
