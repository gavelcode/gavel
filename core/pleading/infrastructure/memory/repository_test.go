package memory_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	"github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestPleadingRepository_SaveAndFindByID(t *testing.T) {
	repo := memory.NewPleadingRepository()
	ctx := context.Background()

	projectID := projectvo.NewProjectID(uuid.New())

	testTenant := tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	pleading, err := pleadingagg.FilePleading(testTenant, projectID, 1, "Fix bug", "alice", "feature", "main", "abc123")
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, pleading))

	found, err := repo.FindByID(ctx, testTenant, pleading.ID())
	require.NoError(t, err)
	assert.Equal(t, pleading.ID(), found.ID())
	assert.Equal(t, "Fix bug", found.Title())
}

func TestPleadingRepository_FindByID_NotFound(t *testing.T) {
	repo := memory.NewPleadingRepository()
	ctx := context.Background()

	id := pleadingvo.NewPleadingID(uuid.New())
	testTenant := tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	_, err := repo.FindByID(ctx, testTenant, id)
	require.ErrorIs(t, err, pleadingagg.ErrPleadingNotFound)
}
