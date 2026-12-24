package search

import (
	"context"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Source interface {
	Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) ([]SearchResult, error)
}
