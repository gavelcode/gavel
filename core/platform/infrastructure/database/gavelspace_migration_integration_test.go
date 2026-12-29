package database_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
	gavelspacepostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

const gavelspaceNamesMigrationDatabase = "test_gavelspace_names_migration"

func suffixOf(original string) string {
	sum := md5.Sum([]byte(original))
	return "-" + hex.EncodeToString(sum[:])[:8]
}

func TestGavelspacesFromBeforeKeepTheirProjectsWhenTheirNamesAreCleanedAndTheOnesThatCollideAreTold(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, gavelspaceNamesMigrationDatabase)
	_, err := provider.UpTo(ctx, 26)
	require.NoError(t, err)
	tenantID := uuid.MustParse("88888888-0000-0000-0000-000000000001")
	otherTenantID := uuid.MustParse("88888888-0000-0000-0000-000000000002")
	firstProject := uuid.MustParse("88888888-0000-0000-0000-0000000000a1")
	secondProject := uuid.MustParse("88888888-0000-0000-0000-0000000000a2")
	otherProject := uuid.MustParse("88888888-0000-0000-0000-0000000000b1")
	insertTenantWithProject(t, migrated.DB, tenantID, firstProject, "g1")
	insertTenantWithProject(t, migrated.DB, otherTenantID, otherProject, "g2")
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO projects (id, key, name, tenant_id) VALUES ($1, 'second', 'second', $2)`, secondProject, tenantID)
	require.NoError(t, err)

	long := strings.Repeat("x", 3000)
	cases := []struct {
		tenant   uuid.UUID
		stored   string
		want     string
		projects []uuid.UUID
	}{
		{tenantID, "monorepo", "monorepo", []uuid.UUID{firstProject, secondProject}},
		{tenantID, "line\nbreak\n", "line break", []uuid.UUID{firstProject}},
		{tenantID, "  spaced  ", "spaced", []uuid.UUID{secondProject}},
		{tenantID, "Ñandú\ttab", "Ñandú tab", []uuid.UUID{firstProject}},
		{tenantID, "\x01\x1f\x7f\u0085", suffixOf("\x01\x1f\x7f\u0085"), []uuid.UUID{firstProject}},
		{tenantID, "..", ".." + suffixOf(".."), []uuid.UUID{secondProject}},
		{tenantID, ".", "." + suffixOf("."), []uuid.UUID{firstProject}},
		{tenantID, "same", "same", []uuid.UUID{firstProject}},
		{tenantID, "same\n", "same" + suffixOf("same\n"), []uuid.UUID{secondProject}},
		{tenantID, "twin\n", "twin" + suffixOf("twin\n"), []uuid.UUID{firstProject}},
		{tenantID, "twin\t", "twin" + suffixOf("twin\t"), []uuid.UUID{secondProject}},
		{tenantID, long, strings.Repeat("x", 91) + suffixOf(long), []uuid.UUID{firstProject}},
		{tenantID, long + "y", strings.Repeat("x", 91) + suffixOf(long+"y"), []uuid.UUID{secondProject}},
		{otherTenantID, "line\nbreak\n", "line break", []uuid.UUID{otherProject}},
		{otherTenantID, "same\n", "same", []uuid.UUID{otherProject}},
	}
	for _, each := range cases {
		_, err = migrated.DB.ExecContext(ctx, `INSERT INTO gavelspaces (name, tenant_id) VALUES ($1, $2)`, each.stored, each.tenant)
		require.NoError(t, err)
		for _, project := range each.projects {
			_, err = migrated.DB.ExecContext(ctx,
				`INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id, target_pattern) VALUES ($1, $2, $3, '//x/...')`,
				each.stored, each.tenant, project)
			require.NoError(t, err)
		}
	}

	_, err = provider.UpTo(ctx, 27)
	require.NoError(t, err)

	repository := gavelspacepostgres.NewGavelspaceRepository(migrated)
	seen := map[string]bool{}
	for _, each := range cases {
		name, nameErr := gavelspacevo.NewGavelspaceID(each.want)
		require.NoError(t, nameErr, "the cleaned name %q of %.20q is acceptable", each.want, each.stored)
		assert.Equal(t, each.want, name.String(), "the cleaned name of %.20q needs no further cleaning", each.stored)
		assert.LessOrEqual(t, len([]rune(each.want)), gavelspacevo.MaxGavelspaceNameLength)
		key := each.tenant.String() + "/" + each.want
		assert.False(t, seen[key], "two gavelspaces of one tenant ended with the name %q", each.want)
		seen[key] = true

		loaded, findErr := repository.FindByName(ctx, tenant.NewTenantID(each.tenant), name)
		require.NoError(t, findErr, "%.20q is read as %q", each.stored, each.want)
		stored := make([]projectvo.ProjectID, 0, len(each.projects))
		for _, project := range each.projects {
			stored = append(stored, projectvo.NewProjectID(project))
		}
		assert.ElementsMatch(t, stored, loaded.Projects(), "projects of %.20q", each.stored)
		assert.Equal(t, 1, loaded.Version())
	}

	var count int
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT count(*) FROM gavelspaces`).Scan(&count))
	assert.Equal(t, len(cases), count, "no gavelspace was lost")
	var column int
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM information_schema.columns WHERE table_name = 'gavelspace_projects' AND column_name = 'target_pattern'`).Scan(&column))
	assert.Equal(t, 0, column, "the pattern nobody read is gone")
}

func TestTheLinksOfAGavelspaceStillFollowItsDeletionAfterTheMigration(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, gavelspaceNamesMigrationDatabase+"_cascade")
	_, err := provider.UpTo(ctx, 27)
	require.NoError(t, err)
	tenantID, projectID := uuid.MustParse("88888888-0000-0000-0000-000000000003"), uuid.MustParse("88888888-0000-0000-0000-0000000000c1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "g3")
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO gavelspaces (name, tenant_id) VALUES ('mono', $1)`, tenantID)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id) VALUES ('mono', $1, $2)`, tenantID, projectID)
	require.NoError(t, err)

	_, err = migrated.DB.ExecContext(ctx, `DELETE FROM gavelspaces WHERE name = 'mono'`)
	require.NoError(t, err)

	var links, projects int
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT count(*) FROM gavelspace_projects`).Scan(&links))
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projects))
	assert.Equal(t, 0, links)
	assert.Equal(t, 1, projects)
	_, err = migrated.DB.ExecContext(ctx, `INSERT INTO gavelspace_projects (gavelspace_name, tenant_id, project_id) VALUES ('nowhere', $1, $2)`, tenantID, projectID)
	assert.Error(t, err, "a link still needs its gavelspace")
}
