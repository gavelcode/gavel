package listserverruns

import (
	"context"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/runscope"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type RunView struct {
	CommitSHA        string
	Branch           string
	CoveragePercent  *float64
	TotalFindings    *int
	NewFindings      int
	ResolvedFindings int
	VerdictOutcome   string
	JudgedByGate     bool
	Scope            *runscope.Scope
	CreatedAt        time.Time
}

func (run RunView) Approved() bool {
	outcome, err := verdict.NewOutcome(run.VerdictOutcome)
	return err == nil && outcome.Approves()
}

type Finder interface {
	ListRuns(ctx context.Context, project, branch string, limit int) ([]RunView, error)
	DefaultBranch(ctx context.Context, project string) (string, error)
}

type ProjectKeys interface {
	KeyOf(ctx context.Context, name string) (key string, found bool, err error)
}
