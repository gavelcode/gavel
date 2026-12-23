package preparebaseline

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
)

type BaselineFetcher interface {
	FetchBaseline(ctx context.Context, projectKey, branch string) (*RemoteBaseline, error)
}

type RemoteBaseline struct {
	Fingerprints     []string
	ArchViolationIDs []string
	HasPrevious      bool
}

type BaselineRepository interface {
	repositories.BaselineRepository
	Stage(ctx context.Context, staged baseline.Baseline) error
}
