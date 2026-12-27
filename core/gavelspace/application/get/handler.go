package get

import (
	"context"
	"fmt"
)

type Handler struct {
	getter   Finder
	projects ProjectRefs
}

func NewHandler(getter Finder, projects ProjectRefs) *Handler {
	if getter == nil {
		panic("query/gavelspace/get: getter must not be nil")
	}
	if projects == nil {
		panic("query/gavelspace/get: projects must not be nil")
	}
	return &Handler{getter: getter, projects: projects}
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
	detail.Projects, err = h.projects.RefsOf(ctx, tenantID, record.ProjectIDs)
	if err != nil {
		return nil, fmt.Errorf("projects of gavelspace %s: %w", record.Name, err)
	}
	return detail, nil
}
