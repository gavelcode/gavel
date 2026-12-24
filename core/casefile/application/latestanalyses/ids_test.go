package latestanalyses_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := latestanalyses.NewQuery("not-a-uuid", nil)

	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := latestanalyses.NewQuery(uuid.NewString(), []latestanalyses.Request{
		{ProjectID: uuid.NewString(), Branch: "main"},
		{ProjectID: "not-a-uuid", Branch: "main"},
	})

	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project id")
}

func TestNewQueryRefusesABlankBranch(t *testing.T) {
	_, err := latestanalyses.NewQuery(uuid.NewString(), []latestanalyses.Request{{ProjectID: uuid.NewString(), Branch: " "}})

	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "branch")
}
