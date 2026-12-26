package get

import (
	"context"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	GetByID(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID) (*CaseFileDetail, error)
}
