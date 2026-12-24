package getbaseline_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := getbaseline.NewQuery("not-a-uuid", uuid.NewString(), "main")

	require.ErrorIs(t, err, getbaseline.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := getbaseline.NewQuery(uuid.NewString(), "not-a-uuid", "main")

	require.ErrorIs(t, err, getbaseline.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project id")
}
