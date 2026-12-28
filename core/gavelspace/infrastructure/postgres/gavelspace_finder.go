package postgres

import (
	"context"
	"database/sql"
	"fmt"

	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gslist "github.com/usegavel/gavel/core/gavelspace/application/list"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type GavelspaceFinder struct {
	db *database.DB
}

func NewGavelspaceFinder(db *database.DB) *GavelspaceFinder {
	return &GavelspaceFinder{db: db}
}

func (q *GavelspaceFinder) List(ctx context.Context, tenantID tenant.TenantID, limit, offset int) ([]gslist.GavelspaceSummary, int, error) {
	var total int
	if err := q.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM gavelspaces WHERE tenant_id = ?", tenantID.UUID()).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count gavelspaces: %w", err)
	}

	rows, err := q.db.QueryContext(ctx, `
		SELECT g.name,
		       (SELECT COUNT(*) FROM gavelspace_projects WHERE gavelspace_name = g.name AND tenant_id = g.tenant_id) AS project_count,
		       g.created_at
		FROM gavelspaces g
		WHERE g.tenant_id = ?
		ORDER BY g.name
		LIMIT ? OFFSET ?
	`, tenantID.UUID(), limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list gavelspaces: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []gslist.GavelspaceSummary
	for rows.Next() {
		var summary gslist.GavelspaceSummary
		var createdAtStr string
		if err := rows.Scan(&summary.Name, &summary.ProjectCount, &createdAtStr); err != nil {
			return nil, 0, err
		}
		summary.CreatedAt, err = database.ParseTime(createdAtStr)
		if err != nil {
			return nil, 0, database.Unreadable("gavelspace "+summary.Name, fmt.Errorf("created_at: %w", err))
		}
		items = append(items, summary)
	}
	return items, total, rows.Err()
}

func (q *GavelspaceFinder) GetByName(ctx context.Context, tenantID tenant.TenantID, name string) (*gsget.Record, error) {
	var record gsget.Record
	var createdAtStr string
	err := q.db.QueryRowContext(ctx,
		"SELECT name, created_at FROM gavelspaces WHERE name = ? AND tenant_id = ?",
		name, tenantID.UUID()).Scan(&record.Name, &createdAtStr)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: %s", gavelspaceagg.ErrGavelspaceNotFound, name)
		}
		return nil, fmt.Errorf("get gavelspace: %w", err)
	}
	record.CreatedAt, err = database.ParseTime(createdAtStr)
	if err != nil {
		return nil, database.Unreadable("gavelspace "+record.Name, fmt.Errorf("created_at: %w", err))
	}

	record.ProjectIDs, err = q.ProjectIDsOf(ctx, tenantID, name)
	if err != nil {
		return nil, err
	}
	return &record, nil
}
