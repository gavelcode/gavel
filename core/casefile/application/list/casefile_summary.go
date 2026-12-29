package list

import (
	"time"

	"github.com/usegavel/gavel/core/casefile/application/runscope"
)

type CaseFileSummary struct {
	ID               string
	ProjectID        string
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
	CreatedAt        time.Time
	Scope            *runscope.Scope
}
