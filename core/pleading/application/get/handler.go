package get

import (
	"context"
	"fmt"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	getter   Finder
	verdicts Verdicts
	keys     ProjectKeys
}

func NewHandler(getter Finder, verdicts Verdicts, keys ProjectKeys) *Handler {
	if getter == nil {
		panic("query/pleading/get: getter must not be nil")
	}
	if verdicts == nil {
		panic("query/pleading/get: verdicts must not be nil")
	}
	if keys == nil {
		panic("query/pleading/get: keys must not be nil")
	}
	return &Handler{getter: getter, verdicts: verdicts, keys: keys}
}

func (h *Handler) Execute(ctx context.Context, query Query) (*PleadingDetail, error) {
	tenantID := query.TenantID()
	detail, err := h.getter.GetByID(ctx, tenantID, query.ID())
	if err != nil {
		return nil, fmt.Errorf("get pleading %s: %w", query.ID(), err)
	}
	projectID, err := projectvo.ParseProjectID(detail.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("project of pleading %s: %w", detail.ID, err)
	}
	keys, err := h.keys.KeysOf(ctx, tenantID, []projectvo.ProjectID{projectID})
	if err != nil {
		return nil, fmt.Errorf("key of the project of pleading %s: %w", detail.ID, err)
	}
	key, known := keys[detail.ProjectID]
	if !known {
		return nil, fmt.Errorf("project %s of pleading %s has no key", detail.ProjectID, detail.ID)
	}
	detail.ProjectKey = key
	gate, err := h.verdicts.VerdictOf(ctx, tenantID, detail.ProjectID, detail.CommitSHA, detail.RunBranch)
	if err != nil {
		return nil, fmt.Errorf("verdict of pleading %s: %w", detail.ID, err)
	}
	detail.GateResult = gate
	if gate != nil {
		detail.CaseFileID = gate.CaseFileID
	}
	return detail, nil
}
