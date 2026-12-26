package repositories

import (
	"context"
	"time"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type CaseFileRepository interface {
	Save(ctx context.Context, caseFile casefileagg.CaseFile) error
	ReplaceEarlierRuns(ctx context.Context, judged casefileagg.CaseFile) error
	DeleteAbandonedRuns(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, deadline casefilevo.AbandonmentDeadline) error
	CommitSeenAt(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, commitSHA casefilevo.CommitSHA, branch casefilevo.Branch) (time.Time, bool, error)
	FindByID(ctx context.Context, tenantID tenant.TenantID, id casefilevo.CaseFileID) (casefileagg.CaseFile, error)
}
