package savesource

import (
	"context"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Store interface {
	Save(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, files []SourceFile) error
}
