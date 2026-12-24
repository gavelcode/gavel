package get_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/get"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := get.NewQuery("not-a-uuid", uuid.NewString())

	require.ErrorIs(t, err, get.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesACaseFileThatIsNotAUuid(t *testing.T) {
	_, err := get.NewQuery(uuid.NewString(), "not-a-uuid")

	require.ErrorIs(t, err, get.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "case file id")
}
