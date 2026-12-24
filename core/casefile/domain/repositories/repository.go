package repositories

import (
	"context"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type CaseFileRepository interface {
	Save(ctx context.Context, caseFile casefileagg.CaseFile) error
	ReplaceEarlierRuns(ctx context.Context, judged casefileagg.CaseFile) error
	FindByID(ctx context.Context, tenantID tenant.TenantID, id casefilevo.CaseFileID) (casefileagg.CaseFile, error)
}
