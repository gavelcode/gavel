package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func (q *ProjectFinder) KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) (keys map[string]string, err error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(projectIDs)), ",")
	args := make([]any, 0, len(projectIDs)+1)
	args = append(args, tenantID.UUID())
	for _, projectID := range projectIDs {
		args = append(args, projectID.String())
	}

	rows, err := q.db.QueryContext(ctx,
		"SELECT id, key FROM projects WHERE tenant_id = ? AND id IN ("+placeholders+")", args...)
	if err != nil {
		return nil, fmt.Errorf("list project keys: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close project keys: %w", closeErr)
		}
	}()

	keys = make(map[string]string, len(projectIDs))
	for rows.Next() {
		var id, key string
		if scanErr := rows.Scan(&id, &key); scanErr != nil {
			return nil, fmt.Errorf("scan project key: %w", scanErr)
		}
		keys[id] = key
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read project keys: %w", rowsErr)
	}
	return keys, nil
}
