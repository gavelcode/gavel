package filecoverage

import (
	"context"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Coverage struct {
	Covered   []int
	Uncovered []int
}

type Fetcher interface {
	Fetch(ctx context.Context, tenantID tenant.TenantID, caseFileID uuid.UUID, filePath string) (*Coverage, error)
}
