package postgres

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

func (q *GavelspaceFinder) ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspaceName string) (ids []string, err error) {
	rows, err := q.db.QueryContext(ctx, `
		SELECT project_id FROM gavelspace_projects
		WHERE gavelspace_name = ? AND tenant_id = ?
		ORDER BY project_id
	`, gavelspaceName, tenantID.UUID())
	if err != nil {
		return nil, fmt.Errorf("list project ids of gavelspace: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close project ids of gavelspace: %w", closeErr)
		}
	}()

	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			return nil, fmt.Errorf("scan project id: %w", scanErr)
		}
		ids = append(ids, id)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read project ids: %w", rowsErr)
	}
	return ids, nil
}
