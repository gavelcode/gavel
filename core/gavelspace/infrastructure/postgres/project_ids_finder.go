package postgres

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

func (q *GavelspaceFinder) ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspaceName string) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, `
		SELECT project_id FROM gavelspace_projects
		WHERE gavelspace_name = ? AND tenant_id = ?
		ORDER BY project_id
	`, gavelspaceName, tenantID.UUID())
	if err != nil {
		return nil, fmt.Errorf("list project ids of gavelspace: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
