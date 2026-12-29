package memory_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/infrastructure/memory"
)

var (
	otherTenantID = tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	testTime      = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
)

func newGavelspace(t *testing.T, name string) gavelspaceagg.Gavelspace {
	t.Helper()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, projecttest.GavelspaceID(t, name), testTime)
	require.NoError(t, err)
	return gavelspace
}

func TestSaveAndFindByName(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	gavelspace := newGavelspace(t, "my-monorepo")
	project := projectvo.NewProjectID(uuid.New())
	require.NoError(t, gavelspace.Register(project, testTime))

	require.NoError(t, repo.Save(ctx, gavelspace))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Equal(t, gavelspace.ID(), found.ID())
	assert.Equal(t, 1, found.Version())
	require.Len(t, found.Projects(), 1)
	assert.True(t, project.Equal(found.Projects()[0]))
	assert.Empty(t, found.Events())
}

func TestFindByNameNotFound(t *testing.T) {
	repo := memory.NewGavelspaceRepository()

	_, err := repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, "nonexistent"))

	assert.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestSavingANewGavelspaceWhoseNameIsTakenIsRefusedAndKeepsTheOne(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	first := newGavelspace(t, "my-monorepo")
	require.NoError(t, first.Register(projectvo.NewProjectID(uuid.New()), testTime))
	require.NoError(t, repo.Save(ctx, first))

	err := repo.Save(ctx, newGavelspace(t, "my-monorepo"))

	require.ErrorIs(t, err, gavelspaceagg.ErrNameTaken)
	found, err := repo.FindByName(ctx, testTenantID, first.ID())
	require.NoError(t, err)
	assert.Len(t, found.Projects(), 1)
}

func TestEachSaveAdvancesTheVersionAndAStaleOneIsRefused(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "my-monorepo")))
	name := projecttest.GavelspaceID(t, "my-monorepo")
	one, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	other, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, one.Register(projectvo.NewProjectID(uuid.New()), testTime))
	require.NoError(t, other.Register(projectvo.NewProjectID(uuid.New()), testTime))

	require.NoError(t, repo.Save(ctx, one))
	err = repo.Save(ctx, other)

	require.ErrorIs(t, err, gavelspaceagg.ErrConcurrentUpdate)
	found, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	assert.Equal(t, 2, found.Version())
	assert.Len(t, found.Projects(), 1)
}

func TestSavingAGavelspaceThatWasDeletedMeanwhileIsAConflict(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "my-monorepo")))
	name := projecttest.GavelspaceID(t, "my-monorepo")
	found, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, repo.Delete(ctx, testTenantID, name))

	err = repo.Save(ctx, found)

	require.ErrorIs(t, err, gavelspaceagg.ErrConcurrentUpdate)
}

func TestDeleteRemovesOnlyThatGavelspaceAndTheNameCanBeUsedAgain(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "one")))
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "two")))

	require.NoError(t, repo.Delete(ctx, testTenantID, projecttest.GavelspaceID(t, "one")))

	_, err := repo.FindByName(ctx, testTenantID, projecttest.GavelspaceID(t, "one"))
	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
	_, err = repo.FindByName(ctx, testTenantID, projecttest.GavelspaceID(t, "two"))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "one")))
}

func TestDeleteOfAGavelspaceThatIsNotThereIsNotFound(t *testing.T) {
	repo := memory.NewGavelspaceRepository()

	err := repo.Delete(context.Background(), testTenantID, projecttest.GavelspaceID(t, "one"))

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestIsolatesByTenant(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	gavelspace := newGavelspace(t, "my-monorepo")
	require.NoError(t, repo.Save(ctx, gavelspace))

	_, err := repo.FindByName(ctx, otherTenantID, gavelspace.ID())
	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound, "a tenant must not read another tenant's gavelspace")
	err = repo.Delete(ctx, otherTenantID, gavelspace.ID())
	assert.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound, "a tenant must not delete another tenant's gavelspace")
}

func TestAGavelspaceDeletedAndCreatedAgainIsNotTheOneThatWasRead(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "my-monorepo")))
	name := projecttest.GavelspaceID(t, "my-monorepo")
	read, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, repo.Delete(ctx, testTenantID, name))
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "my-monorepo")))
	require.NoError(t, read.Register(projectvo.NewProjectID(uuid.New()), testTime))

	err = repo.Save(ctx, read)

	require.ErrorIs(t, err, gavelspaceagg.ErrConcurrentUpdate)
	found, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	assert.Empty(t, found.Projects())
}

func TestTheVersionOfAGavelspaceIsNeverUsedAgain(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	name := projecttest.GavelspaceID(t, "my-monorepo")
	seen := map[int]bool{}
	for range 4 {
		require.NoError(t, repo.Save(ctx, newGavelspace(t, "my-monorepo")))
		created, err := repo.FindByName(ctx, testTenantID, name)
		require.NoError(t, err)
		require.False(t, seen[created.Version()], "version %d was already used", created.Version())
		seen[created.Version()] = true
		require.NoError(t, created.Register(projectvo.NewProjectID(uuid.New()), testTime))
		require.NoError(t, repo.Save(ctx, created))
		updated, err := repo.FindByName(ctx, testTenantID, name)
		require.NoError(t, err)
		require.False(t, seen[updated.Version()], "version %d was already used", updated.Version())
		seen[updated.Version()] = true
		require.NoError(t, repo.Delete(ctx, testTenantID, name))
	}
}

func saveWith(t *testing.T, repo *memory.GavelspaceRepository, name string, projects ...projectvo.ProjectID) error {
	t.Helper()
	gavelspace := newGavelspace(t, name)
	for _, project := range projects {
		require.NoError(t, gavelspace.Register(project, testTime))
	}
	if err := repo.Save(context.Background(), gavelspace); err != nil {
		return fmt.Errorf("save %s: %w", name, err)
	}
	return nil
}

func TestAProjectBelongsToOneGavelspaceAtMostAndTheRefusalNamesIt(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())
	require.NoError(t, saveWith(t, repo, "shop", project))

	err := saveWith(t, repo, "backend", project)

	require.ErrorIs(t, err, gavelspaceagg.ErrProjectInAnotherGavelspace)
	var taken *gavelspaceagg.ProjectTakenError
	require.ErrorAs(t, err, &taken)
	assert.Equal(t, "shop", taken.Gavelspace().String())
	assert.True(t, project.Equal(taken.Project()))
	assert.Equal(t, failure.Conflict, failure.Of(err))
	_, findErr := repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, "backend"))
	require.ErrorIs(t, findErr, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestAProjectCanMoveToAnotherGavelspaceOnceItIsRemovedFromTheFirst(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	project := projectvo.NewProjectID(uuid.New())
	require.NoError(t, saveWith(t, repo, "shop", project))
	shop, err := repo.FindByName(ctx, testTenantID, projecttest.GavelspaceID(t, "shop"))
	require.NoError(t, err)
	require.NoError(t, shop.Remove(project, testTime))
	require.NoError(t, repo.Save(ctx, shop))

	require.NoError(t, saveWith(t, repo, "backend", project))
}

func TestAGavelspaceKeepsItsProjectsWhenItIsSavedAgain(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	project := projectvo.NewProjectID(uuid.New())
	require.NoError(t, saveWith(t, repo, "shop", project))
	shop, err := repo.FindByName(ctx, testTenantID, projecttest.GavelspaceID(t, "shop"))
	require.NoError(t, err)
	require.NoError(t, shop.Register(projectvo.NewProjectID(uuid.New()), testTime))

	require.NoError(t, repo.Save(ctx, shop))
}

func TestTheSameProjectCanBelongToGavelspacesOfDifferentTenants(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())
	require.NoError(t, saveWith(t, repo, "shop", project))
	other, err := gavelspaceagg.NewGavelspace(otherTenantID, projecttest.GavelspaceID(t, "shop"), testTime)
	require.NoError(t, err)
	require.NoError(t, other.Register(project, testTime))

	require.NoError(t, repo.Save(context.Background(), other))
}
