package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ getfollowedbranches.Finder = (*ProjectFinder)(nil)

func (q *ProjectFinder) FollowedBranchesOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) (followed []getfollowedbranches.Followed, err error) {
	args := []any{tenantID.UUID()}
	where := "tenant_id = ?"
	if len(projectIDs) > 0 {
		where += " AND id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(projectIDs)), ",") + ")"
		for _, projectID := range projectIDs {
			args = append(args, projectID.String())
		}
	}

	rows, err := q.db.QueryContext(ctx, "SELECT id, default_branch FROM projects WHERE "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, fmt.Errorf("list followed branches: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			followed, err = nil, fmt.Errorf("close followed branches: %w", closeErr)
		}
	}()

	for rows.Next() {
		var rawID, rawBranch string
		if scanErr := rows.Scan(&rawID, &rawBranch); scanErr != nil {
			return nil, fmt.Errorf("scan followed branch: %w", scanErr)
		}
		projectID, parseErr := valueobjects.ParseProjectID(rawID)
		if parseErr != nil {
			return nil, database.Unreadable("project "+rawID, fmt.Errorf("id: %w", parseErr))
		}
		followed = append(followed, getfollowedbranches.Followed{ProjectID: projectID, Branch: rawBranch})
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read followed branches: %w", rowsErr)
	}
	return followed, nil
}
