package projectrefs

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/get"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
)

var _ get.ProjectRefs = (*Resolver)(nil)

type Resolver struct {
	summaries *getsummaries.Handler
}

func New(summaries *getsummaries.Handler) *Resolver {
	if summaries == nil {
		panic("projectrefs: getsummaries handler must not be nil")
	}
	return &Resolver{summaries: summaries}
}

func (r *Resolver) RefsOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) ([]get.ProjectRefView, error) {
	query, err := getsummaries.NewQuery(tenantID.String(), projectIDs)
	if err != nil {
		return nil, fmt.Errorf("project summaries query: %w", err)
	}
	result, err := r.summaries.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("summaries of projects: %w", err)
	}
	refs := make([]get.ProjectRefView, 0, len(result.Summaries))
	for _, summary := range result.Summaries {
		refs = append(refs, get.ProjectRefView{ID: summary.ID, Key: summary.Key, Name: summary.Name, DefaultBranch: summary.DefaultBranch, AnalysedBranch: summary.AnalysedBranch, LatestVerdict: summary.LatestVerdict, JudgedByGate: summary.JudgedByGate})
	}
	return refs, nil
}
