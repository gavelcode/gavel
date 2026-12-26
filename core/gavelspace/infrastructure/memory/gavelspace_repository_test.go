package memory_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

func TestGavelspaceRepositorySaveAndFindByName(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()

	gavelspace, err := aggregates.NewGavelspace(testTenantID, gavelspacetest.ID(t, "my-monorepo"))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, gavelspace))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Equal(t, gavelspace.ID(), found.ID())
}

func TestGavelspaceRepositoryFindByNameNotFound(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()

	name, err := valueobjects.NewGavelspaceID("nonexistent")
	require.NoError(t, err)

	_, err = repo.FindByName(ctx, testTenantID, name)
	assert.ErrorIs(t, err, aggregates.ErrGavelspaceNotFound)
}

func TestGavelspaceRepositorySaveOverwrites(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()

	gavelspace, err := aggregates.NewGavelspace(testTenantID, gavelspacetest.ID(t, "my-monorepo"))
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, gavelspace))
	require.NoError(t, repo.Save(ctx, gavelspace))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Equal(t, gavelspace.ID(), found.ID())
}

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func TestGavelspaceRepositoryIsolatesByTenant(t *testing.T) {
	repo := memory.NewGavelspaceRepository()
	ctx := context.Background()

	gavelspace, err := aggregates.NewGavelspace(testTenantID, gavelspacetest.ID(t, "my-monorepo"))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, gavelspace))

	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	_, err = repo.FindByName(ctx, otherTenant, gavelspace.ID())
	assert.ErrorIs(t, err, aggregates.ErrGavelspaceNotFound, "a tenant must not read another tenant's gavelspace")
}
