package filefindings

import (
	"context"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Finding struct {
	Tool          string
	RuleID        string
	Severity      string
	FilePath      string
	Line          int
	Message       string
	FingerprintID string
	Status        string
	Source        string
	CommitSHA     string
	ProjectKey    string
	CaseFileID    string
}

type Fetcher interface {
	Fetch(ctx context.Context, tenantID tenant.TenantID, caseFileID uuid.UUID, filePath string) ([]Finding, error)
}
