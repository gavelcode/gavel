package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var otherTenantID = tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))

func seedOtherTenant(t *testing.T, connection *database.DB) {
	t.Helper()
	_, err := connection.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenantID.UUID(), "other-tenant", "Other Tenant", "active", database.Now())
	require.NoError(t, err)
}

func saveProjectOf(t *testing.T, connection *database.DB, owner tenant.TenantID, key, name string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(owner, projecttest.Key(t, key), projecttest.Name(t, name), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(connection).Save(context.Background(), project))
	return project
}

func TestProjectSearchFinderMatchesByNameOrKey(t *testing.T) {
	connection := setupDB(t)
	byName := saveProjectOf(t, connection, testTenantID, "svc-a", "Payments Service")
	byKey := saveProjectOf(t, connection, testTenantID, "payments-web", "Storefront")
	saveProjectOf(t, connection, testTenantID, "unrelated", "Unrelated")

	matches, err := projectpostgres.NewProjectSearchFinder(connection).FindOrderedByName(context.Background(), testTenantID, "Payments Service", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, byName.ID().String(), matches[0].ID)
	assert.Equal(t, "svc-a", matches[0].Key)
	assert.Equal(t, "Payments Service", matches[0].Name)

	matches, err = projectpostgres.NewProjectSearchFinder(connection).FindOrderedByName(context.Background(), testTenantID, "payments-web", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, byKey.ID().String(), matches[0].ID)
}

func TestProjectSearchFinderNeverReturnsAnotherTenantsProjects(t *testing.T) {
	connection := setupDB(t)
	seedOtherTenant(t, connection)
	saveProjectOf(t, connection, otherTenantID, "payments", "Payments Service")
	mine := saveProjectOf(t, connection, testTenantID, "payments-mine", "Payments Mine")
	finder := projectpostgres.NewProjectSearchFinder(connection)

	matches, err := finder.FindOrderedByName(context.Background(), testTenantID, "ayments", 10)

	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, mine.ID().String(), matches[0].ID)

	matches, err = projectpostgres.NewProjectSearchFinder(connection).FindOrderedByName(context.Background(), tenant.NewTenantID(uuid.New()), "ayments", 10)
	require.NoError(t, err)
	assert.Empty(t, matches)
}

func TestProjectSearchFinderTreatsLikeWildcardsAsText(t *testing.T) {
	connection := setupDB(t)
	saveProjectOf(t, connection, testTenantID, "esc-pct", "100% Coverage")
	saveProjectOf(t, connection, testTenantID, "esc-under", "A_B_C")
	saveProjectOf(t, connection, testTenantID, "esc-other", "AXBXC")
	finder := projectpostgres.NewProjectSearchFinder(connection)

	matches, err := finder.FindOrderedByName(context.Background(), testTenantID, "100%", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "100% Coverage", matches[0].Name)

	matches, err = finder.FindOrderedByName(context.Background(), testTenantID, "A_B", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "A_B_C", matches[0].Name)
}

func TestProjectSearchFinderOrdersByNameAndStopsAtTheLimit(t *testing.T) {
	connection := setupDB(t)
	saveProjectOf(t, connection, testTenantID, "lim-c", "Limit C")
	saveProjectOf(t, connection, testTenantID, "lim-a", "Limit A")
	saveProjectOf(t, connection, testTenantID, "lim-b", "Limit B")

	matches, err := projectpostgres.NewProjectSearchFinder(connection).FindOrderedByName(context.Background(), testTenantID, "Limit", 2)

	require.NoError(t, err)
	require.Len(t, matches, 2)
	assert.Equal(t, "Limit A", matches[0].Name)
	assert.Equal(t, "Limit B", matches[1].Name)
}

func TestProjectSearchFinderFailsOnACancelledContext(t *testing.T) {
	connection := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := projectpostgres.NewProjectSearchFinder(connection).FindOrderedByName(ctx, testTenantID, "anything", 10)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "search projects")
}

func TestProjectSearchFinderIgnoresTheCaseOfWhatWasTyped(t *testing.T) {
	connection := setupDB(t)
	saveProjectOf(t, connection, testTenantID, "payments-web", "Payments Service")

	byName, err := projectpostgres.NewProjectSearchFinder(connection).FindOrderedByName(context.Background(), testTenantID, "PAYMENTS service", 10)
	require.NoError(t, err)
	byKey, err := projectpostgres.NewProjectSearchFinder(connection).FindOrderedByName(context.Background(), testTenantID, "Payments-WEB", 10)
	require.NoError(t, err)

	assert.Len(t, byName, 1)
	assert.Len(t, byKey, 1)
}
