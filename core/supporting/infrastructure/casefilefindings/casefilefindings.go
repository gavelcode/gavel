package casefilefindings

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/casefile/application/listfindingsbyfile"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/supporting/application/filefindings"
)

var _ filefindings.Fetcher = (*Fetcher)(nil)

type Fetcher struct {
	findings *listfindingsbyfile.Handler
}

func New(findings *listfindingsbyfile.Handler) *Fetcher {
	if findings == nil {
		panic("casefilefindings: listfindingsbyfile handler must not be nil")
	}
	return &Fetcher{findings: findings}
}

func (f *Fetcher) Fetch(ctx context.Context, tenantID tenant.TenantID, caseFileID uuid.UUID, filePath string) ([]filefindings.Finding, error) {
	query, err := listfindingsbyfile.NewQuery(tenantID.String(), caseFileID.String(), filePath)
	if err != nil {
		return nil, fmt.Errorf("findings of file query: %w", err)
	}
	found, err := f.findings.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list findings by file: %w", err)
	}
	views := make([]filefindings.Finding, 0, len(found.Findings))
	for _, view := range found.Findings {
		views = append(views, filefindings.Finding{
			Tool:          view.Tool,
			RuleID:        view.RuleID,
			Severity:      view.Severity,
			FilePath:      view.FilePath,
			Line:          view.Line,
			Message:       view.Message,
			FingerprintID: view.FingerprintID,
			Status:        view.Status,
			Source:        view.Source,
			CommitSHA:     view.CommitSHA,
			ProjectKey:    view.ProjectKey,
			CaseFileID:    view.CaseFileID,
		})
	}
	return views, nil
}
