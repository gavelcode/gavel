package listfindingsbyfile

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	ListByFile(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, filePath string) ([]listfindings.FindingView, error)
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

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	tenantID := query.TenantID()
	views, err := h.finder.ListByFile(ctx, tenantID, query.CaseFileID(), query.FilePath())
	if err != nil {
		return Result{}, fmt.Errorf("list findings of file: %w", err)
	}
	named, err := listfindings.NameProjects(ctx, h.keys, tenantID, views)
	if err != nil {
		return Result{}, fmt.Errorf("name projects of findings: %w", err)
	}
	return Result{Findings: named}, nil
}
