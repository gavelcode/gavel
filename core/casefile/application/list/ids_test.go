package list_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/list"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := list.NewQuery("not-a-uuid", uuid.NewString(), "", 10, 0)

	require.ErrorIs(t, err, list.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := list.NewQuery(uuid.NewString(), "not-a-uuid", "", 10, 0)

	require.ErrorIs(t, err, list.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project id")
}

func TestNewQueryLeavesTheProjectZeroWhenOnlyAGavelspaceIsAsked(t *testing.T) {
	query, err := list.NewQuery(uuid.NewString(), "", "backend", 10, 0)

	require.NoError(t, err)
	assert.True(t, query.ProjectID().IsZero())
}

func TestNewQueryKeepsTheProjectAsked(t *testing.T) {
	projectID := uuid.NewString()

	query, err := list.NewQuery(uuid.NewString(), projectID, "", 10, 0)

	require.NoError(t, err)
	assert.Equal(t, projectID, query.ProjectID().String())
}
