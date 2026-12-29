package postgres_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func savedFollowing(t *testing.T, repo *projectpostgres.Repository, key, branch string) projectagg.Project {
	t.Helper()
	followed, err := valueobjects.NewBranch(branch)
	require.NoError(t, err)
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment, projectagg.FollowingBranch(followed))
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func TestFollowedBranchesOfAnswersTheDefaultBranchOfEachProject(t *testing.T) {
	database := setupDB(t)
	repo := projectpostgres.NewRepository(database)
	alpha := savedFollowing(t, repo, "alpha", "main")
	beta := savedFollowing(t, repo, "beta", "trunk")
	savedFollowing(t, repo, "gamma", "develop")

	asked, err := projectpostgres.NewProjectFinder(database).FollowedBranchesOf(context.Background(), testTenantID, []valueobjects.ProjectID{beta.ID(), alpha.ID()})

	require.NoError(t, err)
	branches := map[string]string{}
	for _, followed := range asked {
		branches[followed.ProjectID.String()] = followed.Branch
	}
	assert.Equal(t, map[string]string{alpha.ID().String(): "main", beta.ID().String(): "trunk"}, branches)
}

func TestFollowedBranchesOfWithoutIdsAnswersEveryProjectOfTheTenant(t *testing.T) {
	database := setupDB(t)
	repo := projectpostgres.NewRepository(database)
	savedFollowing(t, repo, "alpha", "main")
	savedFollowing(t, repo, "beta", "trunk")

	all, err := projectpostgres.NewProjectFinder(database).FollowedBranchesOf(context.Background(), testTenantID, nil)

	require.NoError(t, err)
	assert.Len(t, all, 2)
}

func TestFollowedBranchesOfAnswersAStoredBranchTheDomainWouldRefuseWithoutFailingTheOthers(t *testing.T) {
	database := setupDB(t)
	repo := projectpostgres.NewRepository(database)
	detached := savedFollowing(t, repo, "detached", "main")
	healthy := savedFollowing(t, repo, "healthy", "main")
	_, err := database.ExecContext(context.Background(), "UPDATE projects SET default_branch = 'HEAD' WHERE id = ?", detached.ID().UUID())
	require.NoError(t, err)

	all, err := projectpostgres.NewProjectFinder(database).FollowedBranchesOf(context.Background(), testTenantID, nil)

	require.NoError(t, err)
	branches := map[string]string{}
	for _, followed := range all {
		branches[followed.ProjectID.String()] = followed.Branch
	}
	assert.Equal(t, map[string]string{detached.ID().String(): "HEAD", healthy.ID().String(): "main"}, branches)
}

func TestFollowedBranchesOfReturnsErrorOnCancelledContext(t *testing.T) {
	database := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := projectpostgres.NewProjectFinder(database).FollowedBranchesOf(ctx, testTenantID, nil)

	assert.Error(t, err)
}

func TestFollowedBranchesOfAnswersTheFormerDefaultBranchesToo(t *testing.T) {
	database := setupDB(t)
	repo := projectpostgres.NewRepository(database)
	saved := savedFollowing(t, repo, "alpha", "master")
	project, err := repo.FindByID(context.Background(), testTenantID, saved.ID())
	require.NoError(t, err)
	renamed, err := valueobjects.NewBranch("main")
	require.NoError(t, err)
	_, err = project.FollowDefaultBranch(renamed, projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), project))

	asked, err := projectpostgres.NewProjectFinder(database).FollowedBranchesOf(context.Background(), testTenantID, []valueobjects.ProjectID{project.ID()})

	require.NoError(t, err)
	require.Len(t, asked, 1)
	assert.Equal(t, "main", asked[0].Branch)
	assert.Equal(t, []string{"master"}, asked[0].Former)
}
