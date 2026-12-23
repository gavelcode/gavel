package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

func (q *ProjectFinder) KeysOf(ctx context.Context, tenantID tenant.TenantID, projectIDs []string) (map[string]string, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(projectIDs)), ",")
	args := make([]any, 0, len(projectIDs)+1)
	args = append(args, tenantID.UUID())
	for _, projectID := range projectIDs {
		args = append(args, projectID)
	}

	rows, err := q.db.QueryContext(ctx,
		"SELECT id, key FROM projects WHERE tenant_id = ? AND id IN ("+placeholders+")", args...)
	if err != nil {
		return nil, fmt.Errorf("list project keys: %w", err)
	}
	defer func() { _ = rows.Close() }()

	keys := make(map[string]string, len(projectIDs))
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		keys[id] = key
	}
	return keys, rows.Err()
}
