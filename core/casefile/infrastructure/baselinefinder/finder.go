package baselinefinder

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ getbaseline.Finder = (*Finder)(nil)

type Finder struct {
	baselines repositories.BaselineRepository
}

func New(baselines repositories.BaselineRepository) *Finder {
	if baselines == nil {
		panic("baselinefinder: baselines repository must not be nil")
	}
	return &Finder{baselines: baselines}
}

func (f *Finder) Find(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branches ...casefilevo.Branch) (getbaseline.Result, bool, error) {
	reference, found, err := services.FirstBaselineOf(ctx, f.baselines, tenantID, projectID, branches)
	if err != nil {
		return getbaseline.Result{}, false, fmt.Errorf("read stored baseline: %w", err)
	}
	if !found {
		return getbaseline.Result{}, false, nil
	}
	known := reference.Standing()
	var coveragePercent *float64
	if percent, measured := known.Coverage().Percent(); measured {
		coveragePercent = &percent
	}
	return getbaseline.Result{
		CoverageScope:         coverageScopeOf(known.Coverage()),
		CoverageHasFiles:      known.Coverage().HasFiles(),
		Branch:                reference.Branch().String(),
		Fingerprints:          nonNilStrings(known.Fingerprints()),
		FingerprintsBySubtype: bySubtypeName(known.Findings()),
		ArchIDs:               nonNilStrings(known.ViolationIDs()),
		ArchKnown:             known.Violations().IsKnown(),
		FindingsKnown:         known.Findings().IsKnown(),
		CoveragePercent:       coveragePercent,
		HasPrevious:           !known.IsEmpty(),
		FindingOrigins:        originsOf(known.Findings().Origins()),
		ViolationOrigins:      originsOf(known.Violations().Origins()),
	}, true, nil
}

func bySubtypeName(findings standing.Findings) map[string][]string {
	named := make(map[string][]string)
	for subtype, fingerprints := range findings.BySubtype() {
		named[subtype.String()] = nonNilStrings(fingerprints)
	}
	return named
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func originsOf(origins map[string]standing.Origin) map[string]getbaseline.Origin {
	published := make(map[string]getbaseline.Origin, len(origins))
	for key, origin := range origins {
		source, _ := origin.Source()
		place, _ := origin.Place()
		published[key] = getbaseline.Origin{Source: source.String(), Place: place}
	}
	return published
}

func coverageScopeOf(coverage standing.Coverage) *getbaseline.CoverageScope {
	scope, known := coverage.Scope()
	if !known {
		return nil
	}
	published := &getbaseline.CoverageScope{Pattern: scope.Pattern().String(), Excludes: []string{}}
	for _, exclude := range scope.Excludes() {
		published.Excludes = append(published.Excludes, exclude.String())
	}
	return published
}
