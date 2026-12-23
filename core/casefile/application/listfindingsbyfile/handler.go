package listfindingsbyfile

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Finder interface {
	ListByFile(ctx context.Context, tenantID, caseFileID, filePath string) ([]listfindings.FindingView, error)
}

type Handler struct {
	finder Finder
	keys   listfindings.ProjectKeys
}

func NewHandler(finder Finder, keys listfindings.ProjectKeys) *Handler {
	if finder == nil {
		panic("listfindingsbyfile: finder must not be nil")
	}
	if keys == nil {
		panic("listfindingsbyfile: keys must not be nil")
	}
	return &Handler{finder: finder, keys: keys}
}

func (h *Handler) ListByFile(ctx context.Context, tenantID, caseFileID, filePath string) ([]listfindings.FindingView, error) {
	tenantUUID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return nil, fmt.Errorf("tenant id: %w", err)
	}
	views, err := h.finder.ListByFile(ctx, tenantID, caseFileID, filePath)
	if err != nil {
		return nil, fmt.Errorf("list findings of file: %w", err)
	}
	named, err := listfindings.NameProjects(ctx, h.keys, tenantUUID, views)
	if err != nil {
		return nil, fmt.Errorf("name projects of findings: %w", err)
	}
	return named, nil
}
