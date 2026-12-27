package postgres

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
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

func (f *FindingSearchFinder) Find(ctx context.Context, tenantID tenant.TenantID, followed []listfindings.ProjectBranch, text string, limit int) (matches []searchfindings.Match, err error) {
	if len(followed) == 0 {
		return nil, nil
	}
	pattern := "%" + database.EscapeLike(text) + "%"
	latestRuns, args := latestRunsOf(tenantID, followed)
	args = append(args, pattern, pattern, limit)
	rows, err := f.db.QueryContext(ctx, `
		SELECT CAST(f.id AS TEXT), f.rule_id, f.file_path, f.line, CAST(f.casefile_id AS TEXT), CAST(f.project_id AS TEXT)
		FROM findings f
		WHERE f.casefile_id IN (`+latestRuns+`)
		  AND `+worstReportOfEachFingerprint+`
		  AND (f.rule_id ILIKE ? ESCAPE '\' OR f.file_path ILIKE ? ESCAPE '\')
		ORDER BY f.created_at DESC, f.id DESC
		LIMIT ?
	`, args...)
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
		if scanErr := rows.Scan(&match.ID, &match.RuleID, &match.FilePath, &match.Line, &match.CaseFileID, &match.ProjectID); scanErr != nil {
			return nil, fmt.Errorf("scan finding search: %w", scanErr)
		}
		matches = append(matches, match)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read finding search: %w", rowsErr)
	}
	return matches, nil
}
