package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
	gavelspacepostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

const gavelspaceOwnerMigrationDatabase = "test_gavelspace_owner_migration"

func TestAProjectInSeveralGavelspacesStaysInTheOldestOneAndCannotBeInTwoAgain(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, gavelspaceOwnerMigrationDatabase)
	_, err := provider.UpTo(ctx, 33)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000001")
	otherTenantID := uuid.MustParse("99999999-0000-0000-0000-000000000002")
	shared := uuid.MustParse("99999999-0000-0000-0000-0000000000a1")
	alone := uuid.MustParse("99999999-0000-0000-0000-0000000000a2")
	otherTenantsProject := uuid.MustParse("99999999-0000-0000-0000-0000000000b1")
	insertTenantWithProject(t, migrated.DB, tenantID, shared, "o1")
	insertTenantWithProject(t, migrated.DB, otherTenantID, otherTenantsProject, "o2")
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO projects (id, key, name, tenant_id) VALUES ($1, 'alone', 'alone', $2)`, alone, tenantID)
	require.NoError(t, err)

	gavelspaces := []struct {
		tenant   uuid.UUID
		name     string
		created  string
		version  int
		projects []uuid.UUID
	}{
		{tenantID, "newest", "2026-03-01T00:00:00Z", 4, []uuid.UUID{shared, alone}},
		{tenantID, "oldest", "2026-01-01T00:00:00Z", 7, []uuid.UUID{shared}},
		{tenantID, "middle", "2026-02-01T00:00:00Z", 1, []uuid.UUID{shared}},
		{otherTenantID, "newest", "2026-03-01T00:00:00Z", 2, []uuid.UUID{otherTenantsProject}},
	}
	for _, each := range gavelspaces {
		_, err = migrated.DB.ExecContext(ctx, `INSERT INTO gavelspaces (name, tenant_id, version, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`, each.name, each.tenant, each.version, each.created)
		require.NoError(t, err)
		for _, project := range each.projects {
			_, err = migrated.DB.ExecContext(ctx, `INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id) VALUES ($1, $2, $3)`, each.name, each.tenant, project)
			require.NoError(t, err)
		}
	}

	_, err = provider.UpTo(ctx, 34)
	require.NoError(t, err)

	repository := gavelspacepostgres.NewGavelspaceRepository(migrated)
	projectsOf := func(tenantKey uuid.UUID, name string) []string {
		id, idErr := gavelspacevo.NewGavelspaceID(name)
		require.NoError(t, idErr)
		found, findErr := repository.FindByName(ctx, tenant.NewTenantID(tenantKey), id)
		require.NoError(t, findErr)
		listed := make([]string, 0, len(found.Projects()))
		for _, project := range found.Projects() {
			listed = append(listed, project.String())
		}
		return listed
	}
	assert.ElementsMatch(t, []string{shared.String()}, projectsOf(tenantID, "oldest"))
	assert.Empty(t, projectsOf(tenantID, "middle"))
	assert.ElementsMatch(t, []string{alone.String()}, projectsOf(tenantID, "newest"))
	assert.ElementsMatch(t, []string{otherTenantsProject.String()}, projectsOf(otherTenantID, "newest"))

	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id) VALUES ('middle', $1, $2)`, tenantID, shared)
	require.Error(t, err, "the index refuses a second gavelspace for the project")

	oldest, err := gavelspacevo.NewGavelspaceID("oldest")
	require.NoError(t, err)
	read, err := repository.FindByName(ctx, tenant.NewTenantID(tenantID), oldest)
	require.NoError(t, err)
	assert.Equal(t, 7, read.Version(), "versions of before are kept")
	require.NoError(t, repository.Delete(ctx, tenant.NewTenantID(tenantID), oldest))
	fresh, err := gavelspaceagg.NewGavelspace(tenant.NewTenantID(tenantID), oldest, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, repository.Save(ctx, fresh))
	recreated, err := repository.FindByName(ctx, tenant.NewTenantID(tenantID), oldest)
	require.NoError(t, err)
	assert.Equal(t, 8, recreated.Version(), "a gavelspace deleted and created again does not start over")
}
