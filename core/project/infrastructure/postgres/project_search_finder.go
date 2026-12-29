package postgres

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
)

type ProjectSearchFinder struct {
	db *database.DB
}

func NewProjectSearchFinder(db *database.DB) *ProjectSearchFinder {
	return &ProjectSearchFinder{db: db}
}

func (f *ProjectSearchFinder) FindOrderedByName(ctx context.Context, tenantID tenant.TenantID, text string, limit int) (matches []searchprojects.Match, err error) {
	pattern := "%" + database.EscapeLike(text) + "%"
	rows, err := f.db.QueryContext(ctx, `
		SELECT p.id, p.key, p.name
		FROM projects p
		WHERE p.tenant_id = ? AND (p.name ILIKE ? ESCAPE '\' OR p.key ILIKE ? ESCAPE '\')
		ORDER BY p.name, p.id
		LIMIT ?
	`, tenantID.UUID(), pattern, pattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search projects: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			matches, err = nil, fmt.Errorf("close project search: %w", closeErr)
		}
	}()

	for rows.Next() {
		var match searchprojects.Match
		if scanErr := rows.Scan(&match.ID, &match.Key, &match.Name); scanErr != nil {
			return nil, fmt.Errorf("scan project search: %w", scanErr)
		}
		matches = append(matches, match)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read project search: %w", rowsErr)
	}
	return matches, nil
}
