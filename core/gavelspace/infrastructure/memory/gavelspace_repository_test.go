package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenantID  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	otherTenantID = tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	testTime      = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
)

func newGavelspace(t *testing.T, name string) aggregates.Gavelspace {
	t.Helper()
	gavelspace, err := aggregates.NewGavelspace(testTenantID, gavelspacetest.ID(t, name), testTime)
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

	_, err := repo.FindByName(context.Background(), testTenantID, gavelspacetest.ID(t, "nonexistent"))

	assert.ErrorIs(t, err, aggregates.ErrGavelspaceNotFound)
}

func TestSavingANewGavelspaceWhoseNameIsTakenIsRefusedAndKeepsTheOne(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	first := newGavelspace(t, "my-monorepo")
	require.NoError(t, first.Register(projectvo.NewProjectID(uuid.New()), testTime))
	require.NoError(t, repo.Save(ctx, first))

	err := repo.Save(ctx, newGavelspace(t, "my-monorepo"))

	require.ErrorIs(t, err, aggregates.ErrNameTaken)
	found, err := repo.FindByName(ctx, testTenantID, first.ID())
	require.NoError(t, err)
	assert.Len(t, found.Projects(), 1)
}

func TestEachSaveAdvancesTheVersionAndAStaleOneIsRefused(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "my-monorepo")))
	name := gavelspacetest.ID(t, "my-monorepo")
	one, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	other, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, one.Register(projectvo.NewProjectID(uuid.New()), testTime))
	require.NoError(t, other.Register(projectvo.NewProjectID(uuid.New()), testTime))

	require.NoError(t, repo.Save(ctx, one))
	err = repo.Save(ctx, other)

	require.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
	found, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	assert.Equal(t, 2, found.Version())
	assert.Len(t, found.Projects(), 1)
}

func TestSavingAGavelspaceThatWasDeletedMeanwhileIsAConflict(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "my-monorepo")))
	name := gavelspacetest.ID(t, "my-monorepo")
	found, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, repo.Delete(ctx, testTenantID, name))

	err = repo.Save(ctx, found)

	require.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
}

func TestDeleteRemovesOnlyThatGavelspaceAndTheNameCanBeUsedAgain(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "one")))
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "two")))

	require.NoError(t, repo.Delete(ctx, testTenantID, gavelspacetest.ID(t, "one")))

	_, err := repo.FindByName(ctx, testTenantID, gavelspacetest.ID(t, "one"))
	require.ErrorIs(t, err, aggregates.ErrGavelspaceNotFound)
	_, err = repo.FindByName(ctx, testTenantID, gavelspacetest.ID(t, "two"))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, newGavelspace(t, "one")))
}

func TestDeleteOfAGavelspaceThatIsNotThereIsNotFound(t *testing.T) {
	repo := memory.NewGavelspaceRepository()

	err := repo.Delete(context.Background(), testTenantID, gavelspacetest.ID(t, "one"))

	require.ErrorIs(t, err, aggregates.ErrGavelspaceNotFound)
}

func TestIsolatesByTenant(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()
	gavelspace := newGavelspace(t, "my-monorepo")
	require.NoError(t, repo.Save(ctx, gavelspace))

	_, err := repo.FindByName(ctx, otherTenantID, gavelspace.ID())
	require.ErrorIs(t, err, aggregates.ErrGavelspaceNotFound, "a tenant must not read another tenant's gavelspace")
	err = repo.Delete(ctx, otherTenantID, gavelspace.ID())
	assert.ErrorIs(t, err, aggregates.ErrGavelspaceNotFound, "a tenant must not delete another tenant's gavelspace")
}
