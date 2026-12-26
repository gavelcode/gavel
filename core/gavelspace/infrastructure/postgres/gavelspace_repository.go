package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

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

	if err := r.writeGavelspace(ctx, transaction, gavelspace); err != nil {
		return err
	}
	if err := r.replaceProjects(ctx, transaction, gavelspace); err != nil {
		return fmt.Errorf("replace project refs: %w", err)
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit gavelspace %s: %w", gavelspace.ID(), err)
	}
	return nil
}

func (r *Repository) writeGavelspace(ctx context.Context, transaction *database.Tx, gavelspace gavelspaceagg.Gavelspace) error {
	if gavelspace.Version() == 0 {
		_, err := transaction.ExecContext(ctx,
			"INSERT INTO gavelspaces (name, tenant_id, version) VALUES (?, ?, 1)",
			gavelspace.ID().String(), gavelspace.TenantID().UUID())
		if database.IsUniqueViolation(err, "gavelspaces_pkey") {
			return fmt.Errorf("%w: %s", gavelspaceagg.ErrNameTaken, gavelspace.ID())
		}
		if err != nil {
			return fmt.Errorf("insert gavelspace: %w", err)
		}
		return nil
	}
	result, err := transaction.ExecContext(ctx, `
		UPDATE gavelspaces SET updated_at = ?, version = version + 1
		WHERE tenant_id = ? AND name = ? AND version = ?
	`, database.Now(), gavelspace.TenantID().UUID(), gavelspace.ID().String(), gavelspace.Version())
	if err != nil {
		return fmt.Errorf("update gavelspace: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update gavelspace: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s at version %d", gavelspaceagg.ErrConcurrentUpdate, gavelspace.ID(), gavelspace.Version())
	}
	return nil
}

func (r *Repository) replaceProjects(ctx context.Context, transaction *database.Tx, gavelspace gavelspaceagg.Gavelspace) error {
	_, err := transaction.ExecContext(ctx,
		"DELETE FROM gavelspace_projects WHERE gavelspace_name = ? AND tenant_id = ?",
		gavelspace.ID().String(), gavelspace.TenantID().UUID())
	if err != nil {
		return err
	}
	for _, project := range gavelspace.Projects() {
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id)
			VALUES (?, ?, ?)
		`, gavelspace.ID().String(), gavelspace.TenantID().UUID(), project.UUID())
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) FindByName(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) (gavelspaceagg.Gavelspace, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT g.version, gp.project_id
		FROM gavelspaces g
		LEFT JOIN gavelspace_projects gp ON gp.tenant_id = g.tenant_id AND gp.gavelspace_name = g.name
		WHERE g.tenant_id = ? AND g.name = ?
		ORDER BY gp.project_id
	`, tenantID.UUID(), name.String())
	if err != nil {
		return gavelspaceagg.Gavelspace{}, fmt.Errorf("query gavelspace: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var version int
	var projects []projectvo.ProjectID
	found := false
	for rows.Next() {
		var projectID uuid.NullUUID
		if err := rows.Scan(&version, &projectID); err != nil {
			return gavelspaceagg.Gavelspace{}, fmt.Errorf("scan gavelspace %s: %w", name, err)
		}
		found = true
		if projectID.Valid {
			projects = append(projects, projectvo.NewProjectID(projectID.UUID))
		}
	}
	if err := rows.Err(); err != nil {
		return gavelspaceagg.Gavelspace{}, fmt.Errorf("read gavelspace %s: %w", name, err)
	}
	if !found {
		return gavelspaceagg.Gavelspace{}, fmt.Errorf("%w: %s", gavelspaceagg.ErrGavelspaceNotFound, name)
	}
	rebuilt, err := gavelspaceagg.ReconstituteGavelspace(name, tenantID, projects, version)
	if err != nil {
		return gavelspaceagg.Gavelspace{}, fmt.Errorf("rebuild gavelspace %s: %w", name, err)
	}
	return rebuilt, nil
}

func (r *Repository) Delete(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) error {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM gavelspaces WHERE tenant_id = ? AND name = ?",
		tenantID.UUID(), name.String())
	if err != nil {
		return fmt.Errorf("delete gavelspace %s: %w", name, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete gavelspace %s: %w", name, err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", gavelspaceagg.ErrGavelspaceNotFound, name)
	}
	return nil
}
