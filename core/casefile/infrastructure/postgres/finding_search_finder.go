package postgres

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type FindingSearchFinder struct {
	db *database.DB
}

func NewFindingSearchFinder(db *database.DB) *FindingSearchFinder {
	return &FindingSearchFinder{db: db}
}

func (f *FindingSearchFinder) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit int) (matches []searchfindings.Match, err error) {
	pattern := "%" + database.EscapeLike(text) + "%"
	rows, err := f.db.QueryContext(ctx, `
		SELECT CAST(f.id AS TEXT), f.rule_id, f.file_path, f.line, CAST(f.casefile_id AS TEXT)
		FROM findings f
		WHERE f.casefile_id IN (SELECT id FROM casefiles WHERE tenant_id = ?)
		  AND `+worstReportOfEachFingerprint+`
		  AND (f.rule_id LIKE ? ESCAPE '\' OR f.file_path LIKE ? ESCAPE '\')
		ORDER BY f.created_at DESC, f.id DESC
		LIMIT ?
	`, tenantID.UUID(), pattern, pattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search findings: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			matches, err = nil, fmt.Errorf("close finding search: %w", closeErr)
		}
	}()

	for rows.Next() {
		var match searchfindings.Match
		if scanErr := rows.Scan(&match.ID, &match.RuleID, &match.FilePath, &match.Line, &match.CaseFileID); scanErr != nil {
			return nil, fmt.Errorf("scan finding search: %w", scanErr)
		}
		matches = append(matches, match)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read finding search: %w", rowsErr)
	}
	return matches, nil
}
