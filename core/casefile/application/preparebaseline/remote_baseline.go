package preparebaseline

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type BaselineFetcher interface {
	FetchBaseline(ctx context.Context, projectKey string) (*RemoteBaseline, error)
	DefaultBranch(ctx context.Context, projectKey string) (string, error)
}

type Origin struct {
	Source string
	Place  string
}

func (remote RemoteBaseline) findingOrigins() (map[string]standing.Origin, error) {
	return originsOf(remote.FindingOrigins)
}

func (remote RemoteBaseline) violationOrigins() (map[string]standing.Origin, error) {
	return originsOf(remote.ViolationOrigins)
}

func originsOf(remote map[string]Origin) (map[string]standing.Origin, error) {
	origins := make(map[string]standing.Origin, len(remote))
	for key, origin := range remote {
		if origin.Source == "" {
			origins[key] = standing.NewOrigin(evidence.Source{}, origin.Place)
			continue
		}
		source, err := evidence.NewSource(origin.Source)
		if err != nil {
			return nil, fmt.Errorf("origin of %s: %w", key, err)
		}
		origins[key] = standing.NewOrigin(source, origin.Place)
	}
	return origins, nil
}

type RemoteBaseline struct {
	Fingerprints     map[evidence.Subtype][]string
	ArchViolationIDs []string

	ArchViolationsKnown bool
	CoveragePercent     *float64
	CoverageScope       *CoverageScope
	CoverageHasFiles    bool
	HasPrevious         bool
	FindingOrigins      map[string]Origin
	ViolationOrigins    map[string]Origin
}

func (remote RemoteBaseline) coverage() (standing.Coverage, error) {
	if remote.CoveragePercent == nil {
		return standing.Unmeasured(), nil
	}
	measured, err := standing.NewCoverage(*remote.CoveragePercent, nil)
	if err != nil {
		return standing.Coverage{}, fmt.Errorf("coverage %v is not a percentage: %w", *remote.CoveragePercent, err)
	}
	if remote.CoverageHasFiles {
		measured = measured.KnownToHaveFiles()
	}
	if remote.CoverageScope == nil {
		return measured, nil
	}
	scope, err := remote.CoverageScope.scope()
	if err != nil {
		return standing.Coverage{}, fmt.Errorf("scope of the coverage: %w", err)
	}
	return measured.MeasuredOver(scope), nil
}

type CoverageScope struct {
	Pattern  string
	Excludes []string
}

func (published CoverageScope) scope() (projectvo.Scope, error) {
	pattern, err := projectvo.NewTargetPattern(published.Pattern)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("pattern %q: %w", published.Pattern, err)
	}
	excludes := make([]projectvo.TargetPattern, 0, len(published.Excludes))
	for _, each := range published.Excludes {
		exclude, err := projectvo.NewTargetPattern(each)
		if err != nil {
			return projectvo.Scope{}, fmt.Errorf("exclude %q: %w", each, err)
		}
		excludes = append(excludes, exclude)
	}
	scope, err := projectvo.NewScope(pattern, excludes)
	if err != nil {
		return projectvo.Scope{}, fmt.Errorf("read the scope: %w", err)
	}
	return scope, nil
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
