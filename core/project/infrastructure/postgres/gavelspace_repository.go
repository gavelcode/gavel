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
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

type GavelspaceRepository struct {
	db *database.DB
}

func NewGavelspaceRepository(db *database.DB) *GavelspaceRepository {
	return &GavelspaceRepository{db: db}
}

func (r *GavelspaceRepository) Save(ctx context.Context, gavelspace gavelspaceagg.Gavelspace) (err error) {
	transaction, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("roll back the save of gavelspace %s: %w", gavelspace.ID(), rollbackErr))
		}
	}()

	if err := lockGavelspacesOf(ctx, transaction, gavelspace.TenantID()); err != nil {
		return err
	}
	if err := r.writeGavelspace(ctx, transaction, gavelspace); err != nil {
		return err
	}
	if err := r.replaceProjects(ctx, transaction, gavelspace); err != nil {
		var contested *contestedProjectError
		if errors.As(err, &contested) {
			if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				return fmt.Errorf("roll back the save of gavelspace %s before naming its owner: %w", gavelspace.ID(), rollbackErr)
			}
			return r.refuseProject(ctx, gavelspace, contested.project)
		}
		return fmt.Errorf("replace project refs: %w", err)
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit gavelspace %s: %w", gavelspace.ID(), err)
	}
	return nil
}

type contestedProjectError struct {
	project projectvo.ProjectID
}

func (e *contestedProjectError) Error() string {
	return fmt.Sprintf("project %s is in another gavelspace", e.project)
}

func (r *GavelspaceRepository) refuseProject(ctx context.Context, gavelspace gavelspaceagg.Gavelspace, project projectvo.ProjectID) error {
	var owner string
	err := r.db.QueryRowContext(ctx,
		"SELECT gavelspace_name FROM gavelspace_projects WHERE tenant_id = ? AND project_id = ?",
		gavelspace.TenantID().UUID(), project.UUID()).Scan(&owner)
	if err != nil {
		return fmt.Errorf("%w: %s (who owns it could not be read: %w)", gavelspaceagg.ErrProjectInAnotherGavelspace, project, err)
	}
	ownerID, err := gavelspacevo.NewGavelspaceID(owner)
	if err != nil {
		return database.Unreadable("gavelspace "+owner, fmt.Errorf("name: %w", err))
	}
	return gavelspaceagg.NewProjectTakenError(project, ownerID)
}

func (r *GavelspaceRepository) writeGavelspace(ctx context.Context, transaction *database.Tx, gavelspace gavelspaceagg.Gavelspace) error {
	if gavelspace.Version() == 0 {
		_, err := transaction.ExecContext(ctx, `
			WITH issued AS (
				INSERT INTO gavelspace_version_marks (tenant_id, name, version) VALUES (?, ?, 1)
				ON CONFLICT (tenant_id, name) DO UPDATE SET version = gavelspace_version_marks.version + 1
				RETURNING version
			)
			INSERT INTO gavelspaces (name, tenant_id, version)
			SELECT ?, ?, issued.version FROM issued
		`, gavelspace.TenantID().UUID(), gavelspace.ID().String(), gavelspace.ID().String(), gavelspace.TenantID().UUID())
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
	_, err = transaction.ExecContext(ctx, `
		UPDATE gavelspace_version_marks SET version = version + 1
		WHERE tenant_id = ? AND name = ?
	`, gavelspace.TenantID().UUID(), gavelspace.ID().String())
	if err != nil {
		return fmt.Errorf("advance the versions issued to gavelspace %s: %w", gavelspace.ID(), err)
	}
	return nil
}

func (r *GavelspaceRepository) replaceProjects(ctx context.Context, transaction *database.Tx, gavelspace gavelspaceagg.Gavelspace) error {
	_, err := transaction.ExecContext(ctx,
		"DELETE FROM gavelspace_projects WHERE gavelspace_name = ? AND tenant_id = ?",
		gavelspace.ID().String(), gavelspace.TenantID().UUID())
	if err != nil {
		return fmt.Errorf("delete the projects of gavelspace %s: %w", gavelspace.ID(), err)
	}
	for _, project := range gavelspace.Projects() {
		_, err = transaction.ExecContext(ctx, `
			INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id)
			VALUES (?, ?, ?)
		`, gavelspace.ID().String(), gavelspace.TenantID().UUID(), project.UUID())
		if database.IsUniqueViolation(err, "gavelspace_projects_project_key") {
			return &contestedProjectError{project: project}
		}
		if err != nil {
			return fmt.Errorf("insert project %s of gavelspace %s: %w", project, gavelspace.ID(), err)
		}
	}
	return nil
}

func (r *GavelspaceRepository) FindByName(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) (_ gavelspaceagg.Gavelspace, err error) {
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
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close gavelspace %s: %w", name, closeErr)
		}
	}()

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
		return gavelspaceagg.Gavelspace{}, database.Unreadable("gavelspace "+name.String(), fmt.Errorf("reconstitute: %w", err))
	}
	return rebuilt, nil
}

func lockGavelspacesOf(ctx context.Context, transaction *database.Tx, tenantID tenant.TenantID) error {
	_, err := transaction.ExecContext(ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended('gavelspaces:' || ?::text, 0))",
		tenantID.UUID().String())
	if err != nil {
		return fmt.Errorf("wait for the other saves of the gavelspaces of tenant %s: %w", tenantID, err)
	}
	return nil
}

func (r *GavelspaceRepository) Delete(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) (deleteErr error) {
	transaction, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			deleteErr = errors.Join(deleteErr, fmt.Errorf("roll back the deletion of gavelspace %s: %w", name, rollbackErr))
		}
	}()

	if err := lockGavelspacesOf(ctx, transaction, tenantID); err != nil {
		return err
	}
	result, err := transaction.ExecContext(ctx,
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
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit the deletion of gavelspace %s: %w", name, err)
	}
	return nil
}
