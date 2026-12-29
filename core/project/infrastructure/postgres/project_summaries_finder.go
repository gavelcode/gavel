package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func (q *ProjectFinder) SummariesOrderedByName(ctx context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) (summaries []projectlist.ProjectSummary, err error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(projectIDs)), ",")
	args := make([]any, 0, len(projectIDs)+1)
	args = append(args, tenantID.UUID())
	for _, projectID := range projectIDs {
		args = append(args, projectID.String())
	}

	rows, err := q.db.QueryContext(ctx, `
		SELECT p.id, p.key, p.name, p.default_branch, p.created_at
		FROM projects p
		WHERE p.tenant_id = ? AND p.id IN (`+placeholders+`)
		ORDER BY p.name, p.id
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("list project summaries: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			summaries, err = nil, fmt.Errorf("close project summaries: %w", closeErr)
		}
	}()

	for rows.Next() {
		var summary projectlist.ProjectSummary
		var createdAtStr string
		if scanErr := rows.Scan(&summary.ID, &summary.Key, &summary.Name, &summary.DefaultBranch, &createdAtStr); scanErr != nil {
			return nil, fmt.Errorf("scan project summary: %w", scanErr)
		}
		summary.CreatedAt, err = database.ParseTime(createdAtStr)
		if err != nil {
			return nil, database.Unreadable("project "+summary.ID, fmt.Errorf("created_at: %w", err))
		}
		summaries = append(summaries, summary)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read project summaries: %w", rowsErr)
	}
	return summaries, nil
}
