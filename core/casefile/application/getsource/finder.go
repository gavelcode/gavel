package getsource

import (
	"context"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finder interface {
	Find(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, path casefilevo.SourcePath) (Result, error)
}
