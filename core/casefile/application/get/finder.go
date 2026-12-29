package get

import (
	"context"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Finder interface {
	GetByID(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID) (*CaseFileDetail, error)
}

type ProjectKeys interface {
	KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error)
}
