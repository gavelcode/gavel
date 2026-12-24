package getpolicy_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/getpolicy"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := getpolicy.NewQuery("not-a-uuid", uuid.NewString())

	require.ErrorIs(t, err, getpolicy.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := getpolicy.NewQuery(uuid.NewString(), "not-a-uuid")

	require.ErrorIs(t, err, getpolicy.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project id")
}
