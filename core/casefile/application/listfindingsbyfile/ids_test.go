package listfindingsbyfile_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listfindingsbyfile"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := listfindingsbyfile.NewQuery("not-a-uuid", uuid.NewString(), "a.go")

	require.ErrorIs(t, err, listfindingsbyfile.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesACaseFileThatIsNotAUuid(t *testing.T) {
	_, err := listfindingsbyfile.NewQuery(uuid.NewString(), "not-a-uuid", "a.go")

	require.ErrorIs(t, err, listfindingsbyfile.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "case file id")
}

func TestNewQueryLeavesTheCaseFileZeroWhenNoneIsAsked(t *testing.T) {
	query, err := listfindingsbyfile.NewQuery(uuid.NewString(), "", "a.go")

	require.NoError(t, err)
	assert.True(t, query.CaseFileID().IsZero())
}
