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
	ListRuns(ctx context.Context, project string, limit int) ([]RunView, error)
}

type ProjectKeys interface {
	KeyOf(ctx context.Context, name string) (key string, found bool, err error)
}
