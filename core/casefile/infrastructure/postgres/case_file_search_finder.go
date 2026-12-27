package postgres

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type CaseFileSearchFinder struct {
	db *database.DB
}

func NewCaseFileSearchFinder(db *database.DB) *CaseFileSearchFinder {
	return &CaseFileSearchFinder{db: db}
}

func (f *CaseFileSearchFinder) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) (matches []searchcasefiles.Match, err error) {
	pattern := "%" + database.EscapeLike(text) + "%"
	rows, err := f.db.QueryContext(ctx, `
		SELECT c.id, c.commit_sha, c.branch, COALESCE(c.verdict_outcome, ''), CAST(c.project_id AS TEXT)
		FROM casefiles c
		WHERE c.tenant_id = ? AND (c.commit_sha ILIKE ? ESCAPE '\' OR c.branch ILIKE ? ESCAPE '\')
		ORDER BY c.started_at DESC, c.created_at DESC, c.id
		LIMIT ?
	`, tenantID.UUID(), pattern, pattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search case files: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			matches, err = nil, fmt.Errorf("close case file search: %w", closeErr)
		}
	}()

	for rows.Next() {
		var match searchcasefiles.Match
		if scanErr := rows.Scan(&match.ID, &match.CommitSHA, &match.Branch, &match.Outcome, &match.ProjectID); scanErr != nil {
			return nil, fmt.Errorf("scan case file search: %w", scanErr)
		}
		matches = append(matches, match)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read case file search: %w", rowsErr)
	}
	return matches, nil
}
