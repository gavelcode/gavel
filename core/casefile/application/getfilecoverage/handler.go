package getfilecoverage

import (
	"context"
	"fmt"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	Find(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, filePath string) (Result, error)
}

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("getfilecoverage: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	found, err := h.finder.Find(ctx, query.TenantID(), query.CaseFileID(), query.FilePath())
	if err != nil {
		return Result{}, fmt.Errorf("find coverage of file: %w", err)
	}
	return found, nil
}
