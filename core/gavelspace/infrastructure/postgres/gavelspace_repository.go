package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"

	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var errGavelspaceNotFound = failure.New("gavelspace not found", failure.NotFound)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Save(ctx context.Context, gavelspace gavelspaceagg.Gavelspace) error {
	transaction, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	_, err = transaction.ExecContext(ctx, `
		INSERT INTO gavelspaces (name, tenant_id)
		VALUES (?, ?)
		ON CONFLICT(tenant_id, name) DO UPDATE SET
		    updated_at = ?
	`, gavelspace.ID().String(), gavelspace.TenantID().UUID(), database.Now())
	if err != nil {
		return fmt.Errorf("upsert gavelspace: %w", err)
	}

	if err := r.replaceProjectRefs(ctx, transaction, gavelspace); err != nil {
		return fmt.Errorf("replace project refs: %w", err)
	}

	return transaction.Commit()
}

func (r *Repository) replaceProjectRefs(ctx context.Context, transaction *database.Tx, gavelspace gavelspaceagg.Gavelspace) error {
	_, err := transaction.ExecContext(ctx,
		"DELETE FROM gavelspace_projects WHERE gavelspace_name = ? AND tenant_id = ?",
		gavelspace.ID().String(), gavelspace.TenantID().UUID())
	if err != nil {
		return err
	}

	for _, ref := range gavelspace.Projects() {
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id, target_pattern)
			VALUES (?, ?, ?, ?)
		`, gavelspace.ID().String(), gavelspace.TenantID().UUID(), ref.ID().UUID(), ref.TargetPattern())
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) FindByName(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) (gavelspaceagg.Gavelspace, error) {
	var nameStr string
	var tenantIDVal uuid.UUID
	err := r.db.QueryRowContext(ctx,
		"SELECT name, tenant_id FROM gavelspaces WHERE name = ? AND tenant_id = ?",
		name.String(), tenantID.UUID()).Scan(&nameStr, &tenantIDVal)
	if err != nil {
		if err == sql.ErrNoRows {
			return gavelspaceagg.Gavelspace{}, fmt.Errorf("%w: %s", errGavelspaceNotFound, name)
		}
		return gavelspaceagg.Gavelspace{}, fmt.Errorf("query gavelspace: %w", err)
	}

	refs, err := r.loadProjectRefs(ctx, tenantID, nameStr)
	if err != nil {
		return gavelspaceagg.Gavelspace{}, fmt.Errorf("load project refs: %w", err)
	}

	return gavelspaceagg.ReconstituteGavelspace(name, tenant.NewTenantID(tenantIDVal), refs)
}

func (r *Repository) loadProjectRefs(ctx context.Context, tenantID tenant.TenantID, gavelspaceName string) ([]gavelspacevo.ProjectRef, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT project_id, target_pattern
		FROM gavelspace_projects WHERE gavelspace_name = ? AND tenant_id = ?
	`, gavelspaceName, tenantID.UUID())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var refs []gavelspacevo.ProjectRef
	for rows.Next() {
		var projectIDVal uuid.UUID
		var targetPattern string
		if err := rows.Scan(&projectIDVal, &targetPattern); err != nil {
			return nil, err
		}
		projectID := projectvo.NewProjectID(projectIDVal)
		pattern, err := projectvo.NewTargetPattern(targetPattern)
		if err != nil {
			return nil, fmt.Errorf("reconstitute project ref: %w", err)
		}
		ref, err := gavelspacevo.NewProjectRef(projectID, pattern)
		if err != nil {
			return nil, fmt.Errorf("reconstitute project ref: %w", err)
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}
