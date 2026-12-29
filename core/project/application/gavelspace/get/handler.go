package get

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
)

type Handler struct {
	getter    Finder
	summaries *getsummaries.Handler
}

func NewHandler(getter Finder, summaries *getsummaries.Handler) *Handler {
	if getter == nil {
		panic("query/gavelspace/get: getter must not be nil")
	}
	if summaries == nil {
		panic("query/gavelspace/get: getsummaries handler must not be nil")
	}
	return &Handler{getter: getter, summaries: summaries}
}

func (h *Handler) Execute(ctx context.Context, query Query) (*GavelspaceDetail, error) {
	tenantID := query.TenantID()
	record, err := h.getter.GetByName(ctx, tenantID, query.Name().String())
	if err != nil {
		return nil, fmt.Errorf("find gavelspace %s: %w", query.Name(), err)
	}
	detail := &GavelspaceDetail{Name: record.Name, CreatedAt: record.CreatedAt}
	if len(record.ProjectIDs) == 0 {
		return detail, nil
	}
	detail.Projects, err = h.refsOf(ctx, tenantID, record.ProjectIDs)
	if err != nil {
		return nil, fmt.Errorf("projects of gavelspace %s: %w", record.Name, err)
	}
	return detail, nil
}

func (h *Handler) refsOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) ([]ProjectRefView, error) {
	query, err := getsummaries.NewQuery(tenantID.String(), projectIDs)
	if err != nil {
		return nil, fmt.Errorf("project summaries query: %w", err)
	}
	result, err := h.summaries.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("summaries of projects: %w", err)
	}
	refs := make([]ProjectRefView, 0, len(result.Summaries))
	for _, summary := range result.Summaries {
		refs = append(refs, ProjectRefView{ID: summary.ID, Key: summary.Key, Name: summary.Name, DefaultBranch: summary.DefaultBranch, AnalysedBranch: summary.AnalysedBranch, LatestVerdict: summary.LatestVerdict, JudgedByGate: summary.JudgedByGate})
	}
	return refs, nil
}
