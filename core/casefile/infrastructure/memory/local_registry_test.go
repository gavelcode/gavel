package memory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestALocalRunBelongsToNoGavelspaceRegistryAndAcceptsAnyGavelspace(t *testing.T) {
	query, err := checkgavelspace.NewQuery("22222222-2222-2222-2222-222222222222", "33333333-3333-3333-3333-333333333333", "shop")
	require.NoError(t, err)

	require.NoError(t, memory.LocalRegistry{}.Execute(context.Background(), query))
}

func TestALocalRunHasNoKeysToResolve(t *testing.T) {
	key, err := projectvo.NewKey("core")
	require.NoError(t, err)

	_, err = memory.LocalRegistry{}.IDOf(context.Background(), tenant.TenantID{}, key)

	assert.Equal(t, failure.NotFound, failure.Of(err))
}
