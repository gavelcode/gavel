package repositories

import (
	"context"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type CaseFileRepository interface {
	Save(ctx context.Context, caseFile casefileagg.CaseFile) error
	FindByID(ctx context.Context, tenantID tenant.TenantID, id casefilevo.CaseFileID) (casefileagg.CaseFile, error)
	FindByProject(ctx context.Context, projectID projectvo.ProjectID) ([]casefileagg.CaseFile, error)
	FindLatestByBranch(ctx context.Context, projectID projectvo.ProjectID, branch string) (casefileagg.CaseFile, error)
	FindFingerprintIDsByBranch(ctx context.Context, projectID projectvo.ProjectID, branch string) ([]finding.FingerprintID, error)
}
