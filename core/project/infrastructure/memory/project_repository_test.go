package memory_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func TestProjectRepositorySaveAndFindByID(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
	assert.Equal(t, "backend", found.Name())
}

func TestProjectRepositorySaveAndFindByName(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByName(ctx, testTenantID, "backend")
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
}

func TestProjectRepositoryFindByIDNotFound(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()
	id := valueobjects.NewProjectID(uuid.New())
	_, err := repo.FindByID(ctx, testTenantID, id)
	assert.ErrorIs(t, err, memory.ErrProjectNotFound)
}

func TestProjectRepositorySaveAndFindByKey(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByKey(ctx, testTenantID, "backend")
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
}

func TestProjectRepositoryFindByKeyNotFound(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	_, err := repo.FindByKey(ctx, testTenantID, "nonexistent")
	assert.ErrorIs(t, err, memory.ErrProjectNotFound)
}

func TestProjectRepositoryFindByNameNotFound(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	_, err := repo.FindByName(ctx, testTenantID, "nonexistent")
	assert.ErrorIs(t, err, memory.ErrProjectNotFound)
}

func TestProjectRepositorySaveOverwrites(t *testing.T) {
	repo := memory.NewProjectRepository()
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, "//backend/...", found.TargetPattern())

	require.NoError(t, repo.Save(ctx, project))

	found2, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found2.ID())
}
