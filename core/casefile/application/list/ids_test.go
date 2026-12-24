package list_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/list"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := list.NewQuery("not-a-uuid", list.Criteria{ProjectID: uuid.NewString(), Gavelspace: ""}, 10, 0)

	require.ErrorIs(t, err, list.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := list.NewQuery(uuid.NewString(), list.Criteria{ProjectID: "not-a-uuid", Gavelspace: ""}, 10, 0)

	require.ErrorIs(t, err, list.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project id")
}

func TestNewQueryLeavesTheProjectZeroWhenOnlyAGavelspaceIsAsked(t *testing.T) {
	query, err := list.NewQuery(uuid.NewString(), list.Criteria{ProjectID: "", Gavelspace: "backend"}, 10, 0)

	require.NoError(t, err)
	assert.True(t, query.Filters().ProjectID.IsZero())
}

func TestNewQueryKeepsTheProjectAsked(t *testing.T) {
	projectID := uuid.NewString()

	query, err := list.NewQuery(uuid.NewString(), list.Criteria{ProjectID: projectID, Gavelspace: ""}, 10, 0)

	require.NoError(t, err)
	assert.Equal(t, projectID, query.Filters().ProjectID.String())
}

func TestNewQueryLeavesTheBranchZeroWhenNoneIsAsked(t *testing.T) {
	query, err := list.NewQuery(uuid.NewString(), list.Criteria{ProjectID: uuid.NewString()}, 10, 0)

	require.NoError(t, err)
	assert.True(t, query.Filters().Branch.IsZero())
}

func TestNewQueryTreatsABlankBranchAsNoBranch(t *testing.T) {
	query, err := list.NewQuery(uuid.NewString(), list.Criteria{ProjectID: uuid.NewString(), Branch: "  "}, 10, 0)

	require.NoError(t, err)
	assert.True(t, query.Filters().Branch.IsZero())
}

func TestNewQueryKeepsTheBranchAsked(t *testing.T) {
	query, err := list.NewQuery(uuid.NewString(), list.Criteria{ProjectID: uuid.NewString(), Branch: "feature/x"}, 10, 0)

	require.NoError(t, err)
	assert.Equal(t, "feature/x", query.Filters().Branch.String())
}
