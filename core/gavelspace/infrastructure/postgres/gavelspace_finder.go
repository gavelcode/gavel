package postgres

import (
	"context"
	"database/sql"
	"errors"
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
	var items []gslist.GavelspaceSummary
	var total int
	err := database.ReadInOneView(ctx, q.db, "the gavelspace list", func(transaction *database.Tx) error {
		var err error
		items, total, err = listIn(ctx, transaction, tenantID, limit, offset)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list the gavelspaces: %w", err)
	}
	return items, total, nil
}

func listIn(ctx context.Context, reader database.Querier, tenantID tenant.TenantID, limit, offset int) (items []gslist.GavelspaceSummary, total int, err error) {
	if err := reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM gavelspaces WHERE tenant_id = ?", tenantID.UUID()).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count gavelspaces: %w", err)
	}

	rows, err := reader.QueryContext(ctx, `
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
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			items, total, err = nil, 0, fmt.Errorf("close gavelspaces: %w", closeErr)
		}
	}()

	for rows.Next() {
		var summary gslist.GavelspaceSummary
		var createdAtStr string
		if err := rows.Scan(&summary.Name, &summary.ProjectCount, &createdAtStr); err != nil {
			return nil, 0, fmt.Errorf("scan a gavelspace: %w", err)
		}
		summary.CreatedAt, err = database.ParseTime(createdAtStr)
		if err != nil {
			return nil, 0, database.Unreadable("gavelspace "+summary.Name, fmt.Errorf("created_at: %w", err))
		}
		items = append(items, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read gavelspaces: %w", err)
	}
	return items, total, nil
}

func (q *GavelspaceFinder) GetByName(ctx context.Context, tenantID tenant.TenantID, name string) (*gsget.Record, error) {
	var record *gsget.Record
	err := database.ReadInOneView(ctx, q.db, "the gavelspace "+name, func(transaction *database.Tx) error {
		var err error
		record, err = getIn(ctx, transaction, tenantID, name)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("get the gavelspace %s: %w", name, err)
	}
	return record, nil
}

func getIn(ctx context.Context, reader database.Querier, tenantID tenant.TenantID, name string) (*gsget.Record, error) {
	var record gsget.Record
	var createdAtStr string
	err := reader.QueryRowContext(ctx,
		"SELECT name, created_at FROM gavelspaces WHERE name = ? AND tenant_id = ?",
		name, tenantID.UUID()).Scan(&record.Name, &createdAtStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", gavelspaceagg.ErrGavelspaceNotFound, name)
		}
		return nil, fmt.Errorf("get gavelspace: %w", err)
	}
	record.CreatedAt, err = database.ParseTime(createdAtStr)
	if err != nil {
		return nil, database.Unreadable("gavelspace "+record.Name, fmt.Errorf("created_at: %w", err))
	}

	record.ProjectIDs, err = projectIDsIn(ctx, reader, tenantID, name)
	if err != nil {
		return nil, err
	}
	return &record, nil
}
