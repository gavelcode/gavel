package service

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/domain/model"
	"github.com/usegavel/gavel/core/casefile/domain/model/evidence/finding"
	"github.com/usegavel/gavel/core/iam/domain/model/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type CaseFileRepository interface {
	Save(ctx context.Context, caseFile model.CaseFile) error
	FindByID(ctx context.Context, tenantID tenant.TenantID, id model.CaseFileID) (model.CaseFile, error)
	FindByProject(ctx context.Context, projectID valueobjects.ProjectID) ([]model.CaseFile, error)
	FindLatestByBranch(ctx context.Context, projectID valueobjects.ProjectID, branch string) (model.CaseFile, error)
	FindFingerprintIDsByBranch(ctx context.Context, projectID valueobjects.ProjectID, branch string) ([]finding.FingerprintID, error)
}
