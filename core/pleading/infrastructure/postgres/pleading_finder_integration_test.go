package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	pleadingpostgres "github.com/usegavel/gavel/core/pleading/infrastructure/postgres"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func insertProjectWithKey(t *testing.T, testDB *database.DB, key, name string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, name), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	repo := projectpostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func insertPleading(t *testing.T, testDB *database.DB, projectID projectvo.ProjectID, number int, commitSHA string) pleadingagg.Pleading {
	t.Helper()
	pleading, err := pleadingagg.FilePleading(testTenantID, projectID, number, fmt.Sprintf("PR #%d", number), "alice", "feature", "main", commitSHA)
	require.NoError(t, err)
	repo := pleadingpostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(context.Background(), pleading))
	return pleading
}

func TestFinderListByProjectReturnsAll(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	insertPleading(t, testDB, project.ID(), 1, "sha-1")
	insertPleading(t, testDB, project.ID(), 2, "sha-2")

	items, total, err := finder.ListByProject(ctx, testTenantID, project.ID(), "", nil, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, items, 2)
	titles := []string{items[0].Title, items[1].Title}
	assert.Contains(t, titles, "PR #1")
	assert.Contains(t, titles, "PR #2")
}

func TestFinderListByProjectFiltersByStatus(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	open := insertPleading(t, testDB, project.ID(), 1, "sha-1")
	merged := insertPleading(t, testDB, project.ID(), 2, "sha-2")
	require.NoError(t, merged.MarkMerged(time.Now().UTC()))
	repo := pleadingpostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(ctx, merged))

	items, total, err := finder.ListByProject(ctx, testTenantID, project.ID(), "open", nil, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, open.ID().String(), items[0].ID)
}

func TestFinderListByProjectRestrictsToTheGivenProjects(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	ctx := context.Background()

	projectAlpha := insertProjectWithKey(t, testDB, "alpha", "Alpha")
	projectBeta := insertProjectWithKey(t, testDB, "beta", "Beta")
	projectGamma := insertProjectWithKey(t, testDB, "gamma", "Gamma")

	insertPleading(t, testDB, projectAlpha.ID(), 1, "sha-a")
	insertPleading(t, testDB, projectBeta.ID(), 1, "sha-b")
	insertPleading(t, testDB, projectGamma.ID(), 1, "sha-c")

	items, total, err := finder.ListByProject(ctx, testTenantID, projectvo.ProjectID{}, "", []projectvo.ProjectID{projectAlpha.ID(), projectGamma.ID()}, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, items, 2)
	assert.ElementsMatch(t, []string{projectAlpha.ID().String(), projectGamma.ID().String()}, []string{items[0].ProjectID, items[1].ProjectID})

	items, total, err = finder.ListByProject(ctx, testTenantID, projectBeta.ID(), "", []projectvo.ProjectID{projectAlpha.ID()}, 10, 0)
	require.NoError(t, err)
	assert.Zero(t, total, "the project filter and the restriction both apply")
	assert.Empty(t, items)
}

func TestFinderListByProjectNeverShowsAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	ctx := context.Background()
	project := insertTestProject(t, testDB)
	insertPleading(t, testDB, project.ID(), 1, "sha-1")
	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	_, err := testDB.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenant.UUID(), "other-tenant", "Other Tenant", "active", database.Now())
	require.NoError(t, err)

	items, total, err := finder.ListByProject(ctx, otherTenant, projectvo.ProjectID{}, "", nil, 10, 0)

	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, items)
}

func TestFinderListByProjectWithoutFilters(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	insertPleading(t, testDB, project.ID(), 1, "sha-all")

	items, total, err := finder.ListByProject(ctx, testTenantID, projectvo.ProjectID{}, "", nil, 10, 0)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 1)
	assert.GreaterOrEqual(t, len(items), 1)
}

func TestFinderListByProjectPagination(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		insertPleading(t, testDB, project.ID(), i, fmt.Sprintf("sha-page-%d", i))
	}

	items, total, err := finder.ListByProject(ctx, testTenantID, project.ID(), "", nil, 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, items, 2)

	items2, total2, err := finder.ListByProject(ctx, testTenantID, project.ID(), "", nil, 2, 2)
	require.NoError(t, err)
	assert.Equal(t, total, total2)
	assert.Len(t, items2, 1)
}

func TestFinderListByProjectReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := finder.ListByProject(ctx, testTenantID, projectvo.ProjectID{}, "", nil, 10, 0)
	assert.Error(t, err)
}

func TestFinderGetByIDReturnsDetail(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	pleading := insertPleading(t, testDB, project.ID(), 10, "sha-detail")

	detail, err := finder.GetByID(ctx, testTenantID, pleading.ID())
	require.NoError(t, err)
	assert.Equal(t, pleading.ID().String(), detail.ID)
	assert.Equal(t, project.ID().String(), detail.ProjectID)
	assert.Equal(t, 10, detail.Number)
	assert.Equal(t, "PR #10", detail.Title)
	assert.Equal(t, "alice", detail.Petitioner)
	assert.Equal(t, "feature", detail.SourceBranch)
	assert.Equal(t, "main", detail.TargetBranch)
	assert.Equal(t, "sha-detail", detail.CommitSHA)
	assert.Equal(t, "open", detail.Status)
	assert.False(t, detail.CreatedAt.IsZero())
	assert.False(t, detail.UpdatedAt.IsZero())
}

func TestFinderGetByIDNotFound(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)

	_, err := finder.GetByID(context.Background(), testTenantID, pleadingvo.NewPleadingID(uuid.New()))
	require.Error(t, err)
	assert.ErrorIs(t, err, pleadingagg.ErrPleadingNotFound)
}

func TestFinderGetByIDReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)

	pleading := insertPleading(t, testDB, project.ID(), 1, "sha-ctx")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := finder.GetByID(ctx, testTenantID, pleading.ID())
	assert.Error(t, err)
}

func TestFinderListByProjectReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	pleading := insertPleading(t, testDB, project.ID(), 1, "sha-bad-created")

	_, err := testDB.ExecContext(ctx,
		"UPDATE pleadings SET created_at = 'not-a-date' WHERE id = ?",
		pleading.ID().UUID())
	require.NoError(t, err)

	_, _, err = finder.ListByProject(ctx, testTenantID, project.ID(), "", nil, 10, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestFinderListByProjectReturnsErrorOnCorruptedUpdatedAt(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	pleading := insertPleading(t, testDB, project.ID(), 1, "sha-bad-updated")

	_, err := testDB.ExecContext(ctx,
		"UPDATE pleadings SET updated_at = 'not-a-date' WHERE id = ?",
		pleading.ID().UUID())
	require.NoError(t, err)

	_, _, err = finder.ListByProject(ctx, testTenantID, project.ID(), "", nil, 10, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "updated_at")
}

func TestFinderGetByIDReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	pleading := insertPleading(t, testDB, project.ID(), 1, "sha-get-bad-created")

	_, err := testDB.ExecContext(ctx,
		"UPDATE pleadings SET created_at = 'not-a-date' WHERE id = ?",
		pleading.ID().UUID())
	require.NoError(t, err)

	_, err = finder.GetByID(ctx, testTenantID, pleading.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestFinderGetByIDReturnsErrorOnCorruptedUpdatedAt(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	ctx := context.Background()

	pleading := insertPleading(t, testDB, project.ID(), 1, "sha-get-bad-updated")

	_, err := testDB.ExecContext(ctx,
		"UPDATE pleadings SET updated_at = 'not-a-date' WHERE id = ?",
		pleading.ID().UUID())
	require.NoError(t, err)

	_, err = finder.GetByID(ctx, testTenantID, pleading.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "updated_at")
}
