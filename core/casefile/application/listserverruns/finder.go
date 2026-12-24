package listserverruns

import (
	"context"
	"time"
)

type RunView struct {
	CommitSHA        string
	Branch           string
	CoveragePercent  *float64
	TotalFindings    int
	NewFindings      int
	ResolvedFindings int
	VerdictOutcome   string
	CreatedAt        time.Time
}

type Finder interface {
	ListRuns(ctx context.Context, project, branch string, limit int) ([]RunView, error)
	DefaultBranch(ctx context.Context, project string) (string, error)
}

type ProjectKeys interface {
	KeyOf(ctx context.Context, name string) (key string, found bool, err error)
}
