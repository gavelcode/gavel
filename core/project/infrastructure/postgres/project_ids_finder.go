package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func (q *GavelspaceFinder) ProjectIDsOf(ctx context.Context, tenantID tenant.TenantID, gavelspaceName string) (ids []string, err error) {
	return projectIDsIn(ctx, q.db, tenantID, gavelspaceName)
}

func projectIDsIn(ctx context.Context, reader database.Querier, tenantID tenant.TenantID, gavelspaceName string) (ids []string, err error) {
	rows, err := reader.QueryContext(ctx, `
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

func (q *GavelspaceFinder) OwnerOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (string, bool, error) {
	var owner string
	err := q.db.QueryRowContext(ctx,
		"SELECT gavelspace_name FROM gavelspace_projects WHERE tenant_id = ? AND project_id = ?",
		tenantID.UUID(), projectID.UUID()).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read the gavelspace of project %s: %w", projectID, err)
	}
	return owner, true, nil
}
