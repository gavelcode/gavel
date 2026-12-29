package postgres_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingpostgres "github.com/usegavel/gavel/core/pleading/infrastructure/postgres"
	"github.com/usegavel/gavel/core/pleading/pleadingtest"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestPleadingRepositoryKeepsTheContractOfEveryRepository(t *testing.T) {
	pleadingtest.RunRepositoryContract(t, func(t *testing.T) pleadingtest.RepositorySubject {
		t.Helper()
		database := setupDB(t)
		projects := 0
		return pleadingtest.RepositorySubject{
			Repository: pleadingpostgres.NewRepository(database),
			TenantID:   testTenantID,
			NewProjectID: func() projectvo.ProjectID {
				projects++
				return insertProjectWithKey(t, database, fmt.Sprintf("project-%d", projects), "Project").ID()
			},
		}
	})
}

func TestPleadingRepoSaysWhichPleadingCannotBeReadWhenWhatIsStoredIsNotAcceptable(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	repo := pleadingpostgres.NewRepository(database)
	plea := pleadingtest.Filed(t, testTenantID, project.ID(), 5, "fine")
	require.NoError(t, repo.Save(context.Background(), plea))
	for column, value := range map[string]string{"title": " ", "source_branch": "HEAD", "run_branch": "fea\nture", "commit_sha": "a b"} {
		_, err := database.ExecContext(context.Background(), "UPDATE pleadings SET "+column+" = ? WHERE id = ?", value, plea.ID().UUID())
		require.NoError(t, err)

		_, err = repo.FindByNumber(context.Background(), testTenantID, project.ID(), pleadingtest.Number(t, 5))

		require.Error(t, err, column)
		assert.Contains(t, err.Error(), "rebuild", column)
		assert.Equal(t, failure.Internal, failure.Of(err), column)
		assert.Contains(t, err.Error(), "stored pleading 5 of project "+project.ID().String()+" cannot be read: ", column)
		_, err = database.ExecContext(context.Background(), "UPDATE pleadings SET title = 'fine', source_branch = 'feature', run_branch = 'feature', commit_sha = 'abc123' WHERE id = ?", plea.ID().UUID())
		require.NoError(t, err)
	}
}

func TestPleadingRepoReportsAStoreThatIsDownInsteadOfSayingItIsMissing(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	repo := pleadingpostgres.NewRepository(database)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := repo.FindByNumber(ctx, testTenantID, project.ID(), pleadingtest.Number(t, 1))
	require.Error(t, err)
	require.NotErrorIs(t, err, pleadingagg.ErrPleadingNotFound)

	err = repo.Save(ctx, pleadingtest.Filed(t, testTenantID, project.ID(), 1, "t"))
	require.Error(t, err)
	assert.NotErrorIs(t, err, pleadingagg.ErrNumberTaken)
}

func TestPleadingRepoRefusesAProjectThatDoesNotExistInsteadOfFilingIntoNothing(t *testing.T) {
	database := setupDB(t)
	repo := pleadingpostgres.NewRepository(database)

	err := repo.Save(context.Background(), pleadingtest.Filed(t, testTenantID, projectvo.NewProjectID(testProjectGhost), 1, "t"))

	require.Error(t, err)
	assert.NotErrorIs(t, err, pleadingagg.ErrNumberTaken)
}
