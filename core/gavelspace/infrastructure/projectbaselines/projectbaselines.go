package projectbaselines

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/gavelspace/application/showprojects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ showprojects.Baselines = (*Reader)(nil)

type Reader struct {
	baselines *getbaseline.Handler
}

func New(baselines *getbaseline.Handler) *Reader {
	if baselines == nil {
		panic("projectbaselines: getbaseline handler must not be nil")
	}
	return &Reader{baselines: baselines}
}

func (r *Reader) CountsOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (showprojects.Counts, error) {
	query, err := getbaseline.NewQuery(tenantID.String(), projectID.String(), "")
	if err != nil {
		return showprojects.Counts{}, fmt.Errorf("baseline query: %w", err)
	}
	reference, err := r.baselines.Execute(ctx, query)
	if err != nil {
		return showprojects.Counts{}, fmt.Errorf("get baseline: %w", err)
	}
	return showprojects.Counts{
		Findings:        len(reference.Fingerprints),
		Violations:      len(reference.ArchIDs),
		Known:           reference.HasPrevious,
		FindingsKnown:   reference.FindingsKnown,
		ViolationsKnown: reference.ArchKnown,
	}, nil
}
