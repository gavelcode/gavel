package get

import (
	"context"
	"fmt"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	getter Finder
	keys   ProjectKeys
}

func NewHandler(getter Finder, keys ProjectKeys) *Handler {
	if getter == nil {
		panic("query/casefile/get: getter must not be nil")
	}
	if keys == nil {
		panic("query/casefile/get: keys must not be nil")
	}
	return &Handler{getter: getter, keys: keys}
}

func (h *Handler) Execute(ctx context.Context, q Query) (*CaseFileDetail, error) {
	tenantID := q.TenantID()
	detail, err := h.getter.GetByID(ctx, tenantID, q.ID())
	if err != nil {
		return nil, fmt.Errorf("find case file %s: %w", q.ID(), err)
	}
	projectID, err := projectvo.ParseProjectID(detail.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("project of case file %s: %w", detail.ID, err)
	}
	keys, err := h.keys.KeysOf(ctx, tenantID, []projectvo.ProjectID{projectID})
	if err != nil {
		return nil, fmt.Errorf("project key of the case file %s: %w", detail.ID, err)
	}
	named := *detail
	named.ProjectKey = keys[detail.ProjectID]
	return &named, nil
}
