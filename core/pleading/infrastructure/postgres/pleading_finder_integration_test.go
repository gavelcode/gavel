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
	"github.com/usegavel/gavel/core/pleading/pleadingtest"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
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

func insertPleading(t *testing.T, testDB *database.DB, projectID projectvo.ProjectID, number int, commitSHA string, amendedAt time.Time) pleadingagg.Pleading {
	t.Helper()
	pleading, err := pleadingagg.FilePleading(testTenantID, projectID, pleadingtest.Number(t, number),
		pleadingtest.Proposal(t, fmt.Sprintf("PR #%d", number), "alice", "feature", "main"),
		pleadingtest.Run(t, commitSHA, "feature", pleadingtest.Moment), amendedAt)
	require.NoError(t, err)
	require.NoError(t, pleadingpostgres.NewRepository(testDB).Save(context.Background(), pleading))
	return pleading
}

func TestFinderListByProjectReturnsAllWithTheBranchOfTheRun(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	insertPleading(t, testDB, project.ID(), 1, "sha-1", pleadingtest.Moment)
	insertPleading(t, testDB, project.ID(), 2, "sha-2", pleadingtest.Moment.Add(time.Second))

	items, total, err := finder.ListByProject(context.Background(), testTenantID, project.ID(), nil, 10, 0)

	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, items, 2)
	assert.Equal(t, 2, items[0].Number, "the last amended first")
	assert.Equal(t, "feature", items[0].RunBranch)
	assert.Equal(t, "sha-2", items[0].CommitSHA)
	assert.Equal(t, project.ID().String(), items[0].ProjectID)
}

func TestFinderListByProjectOrdersFromTheLastAmendedAndBreaksATieById(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	for number := 1; number <= 5; number++ {
		insertPleading(t, testDB, project.ID(), number, "sha", pleadingtest.Moment)
	}
	older := insertPleading(t, testDB, project.ID(), 6, "sha", pleadingtest.Moment.Add(-time.Hour))
	newest := insertPleading(t, testDB, project.ID(), 7, "sha", pleadingtest.Moment.Add(time.Millisecond))

	items, _, err := finder.ListByProject(context.Background(), testTenantID, project.ID(), nil, 10, 0)

	require.NoError(t, err)
	require.Len(t, items, 7)
	assert.Equal(t, newest.ID().String(), items[0].ID)
	assert.Equal(t, older.ID().String(), items[6].ID)
	tied := make([]string, 0, 5)
	for _, item := range items[1:6] {
		tied = append(tied, item.ID)
	}
	assert.IsIncreasing(t, tied, "the pleadings amended at the same moment come by id")
}

func TestFinderListByProjectReadAPageAtATimeShowsEachPleadingOnce(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	const filed, pageSize = 120, 25
	for number := 1; number <= filed; number++ {
		insertPleading(t, testDB, project.ID(), number, "sha", pleadingtest.Moment)
	}

	seen := make(map[string]bool, filed)
	for offset := 0; offset < filed; offset += pageSize {
		items, total, err := finder.ListByProject(context.Background(), testTenantID, project.ID(), nil, pageSize, offset)
		require.NoError(t, err)
		assert.Equal(t, filed, total)
		for _, item := range items {
			assert.False(t, seen[item.ID], "pleading %d came twice", item.Number)
			seen[item.ID] = true
		}
	}

	assert.Len(t, seen, filed)
}

func TestFinderListByProjectRestrictsToTheGivenProjects(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	one := insertProjectWithKey(t, testDB, "one", "One")
	two := insertProjectWithKey(t, testDB, "two", "Two")
	three := insertProjectWithKey(t, testDB, "three", "Three")
	insertPleading(t, testDB, one.ID(), 1, "a", pleadingtest.Moment)
	insertPleading(t, testDB, two.ID(), 1, "b", pleadingtest.Moment)
	insertPleading(t, testDB, three.ID(), 1, "c", pleadingtest.Moment)

	items, total, err := finder.ListByProject(context.Background(), testTenantID, projectvo.ProjectID{}, []projectvo.ProjectID{one.ID(), two.ID()}, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, items, 2)

	items, total, err = finder.ListByProject(context.Background(), testTenantID, one.ID(), []projectvo.ProjectID{two.ID(), three.ID()}, 10, 0)
	require.NoError(t, err)
	assert.Zero(t, total, "the project filter and the restriction both apply")
	assert.Empty(t, items)
}

func TestFinderListByProjectNeverShowsAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	insertPleading(t, testDB, project.ID(), 1, "sha-1", pleadingtest.Moment)
	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenant.UUID(), "other-tenant", "Other Tenant", "active", database.Now())
	require.NoError(t, err)

	items, total, err := finder.ListByProject(context.Background(), otherTenant, projectvo.ProjectID{}, nil, 10, 0)

	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, items)
}

func TestFinderReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := finder.ListByProject(ctx, testTenantID, projectvo.ProjectID{}, nil, 10, 0)
	require.Error(t, err)
	_, err = finder.GetByID(ctx, testTenantID, pleadingvo.NewPleadingID(uuid.New()))
	require.Error(t, err)
	assert.NotErrorIs(t, err, pleadingagg.ErrPleadingNotFound)
}

func TestFinderGetByIDReturnsDetailWithTheDatesToTheFractionOfASecond(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	moment := pleadingtest.Moment.Add(123456 * time.Microsecond)
	pleading := insertPleading(t, testDB, project.ID(), 10, "sha-detail", moment)

	detail, err := finder.GetByID(context.Background(), testTenantID, pleading.ID())

	require.NoError(t, err)
	assert.Equal(t, pleading.ID().String(), detail.ID)
	assert.Equal(t, project.ID().String(), detail.ProjectID)
	assert.Equal(t, 10, detail.Number)
	assert.Equal(t, "PR #10", detail.Title)
	assert.Equal(t, "alice", detail.Petitioner)
	assert.Equal(t, "feature", detail.SourceBranch)
	assert.Equal(t, "main", detail.TargetBranch)
	assert.Equal(t, "sha-detail", detail.CommitSHA)
	assert.Equal(t, "feature", detail.RunBranch)
	assert.True(t, moment.Equal(detail.FiledAt))
	assert.True(t, moment.Equal(detail.AmendedAt))
}

func TestFinderGetByIDNotFoundIsNotFoundAndNotForAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	project := insertTestProject(t, testDB)
	pleading := insertPleading(t, testDB, project.ID(), 1, "sha", pleadingtest.Moment)

	_, err := finder.GetByID(context.Background(), testTenantID, pleadingvo.NewPleadingID(uuid.New()))
	require.ErrorIs(t, err, pleadingagg.ErrPleadingNotFound)
	_, err = finder.GetByID(context.Background(), tenant.NewTenantID(uuid.New()), pleading.ID())
	require.ErrorIs(t, err, pleadingagg.ErrPleadingNotFound)
}
