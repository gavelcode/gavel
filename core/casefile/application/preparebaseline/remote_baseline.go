package preparebaseline

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type BaselineFetcher interface {
	FetchBaseline(ctx context.Context, projectKey string) (*RemoteBaseline, error)
	DefaultBranch(ctx context.Context, projectKey string) (string, error)
}

type RemoteBaseline struct {
	Fingerprints     map[evidence.Subtype][]string
	ArchViolationIDs []string

	ArchViolationsKnown bool
	CoveragePercent     *float64
	HasPrevious         bool
}

func (remote RemoteBaseline) coverage() (standing.Coverage, error) {
	if remote.CoveragePercent == nil {
		return standing.Unmeasured(), nil
	}
	measured, err := standing.NewCoverage(*remote.CoveragePercent, nil)
	if err != nil {
		return standing.Coverage{}, fmt.Errorf("coverage %v is not a percentage: %w", *remote.CoveragePercent, err)
	}
	return measured, nil
}

func (remote RemoteBaseline) archViolations() standing.Violations {
	if remote.ArchViolationsKnown || len(remote.ArchViolationIDs) > 0 {
		return standing.KnownViolations(remote.ArchViolationIDs)
	}
	return standing.UnknownViolations()
}

type BaselineRepository interface {
	repositories.BaselineRepository
	Stage(ctx context.Context, staged baseline.Baseline) error
}
