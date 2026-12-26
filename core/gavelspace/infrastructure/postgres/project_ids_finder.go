package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

func (q *GavelspaceFinder) ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspaceName string) (ids []string, err error) {
	rows, err := q.db.QueryContext(ctx, `
		SELECT gp.project_id
		FROM gavelspaces g
		LEFT JOIN gavelspace_projects gp ON gp.tenant_id = g.tenant_id AND gp.gavelspace_name = g.name
		WHERE g.tenant_id = ? AND g.name = ?
		ORDER BY gp.project_id
	`, tenantID.UUID(), gavelspaceName)
	if err != nil {
		return nil, fmt.Errorf("list project ids of gavelspace: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close project ids of gavelspace: %w", closeErr)
		}
	}()

	exists := false
	for rows.Next() {
		var linked uuid.NullUUID
		if scanErr := rows.Scan(&linked); scanErr != nil {
			return nil, fmt.Errorf("scan project id: %w", scanErr)
		}
		exists = true
		if linked.Valid {
			ids = append(ids, linked.UUID.String())
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("read project ids: %w", rowsErr)
	}
	if !exists {
		return nil, fmt.Errorf("%w: %s", gavelspaceagg.ErrGavelspaceNotFound, gavelspaceName)
	}
	return ids, nil
}
