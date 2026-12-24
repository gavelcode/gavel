package getfilecoverage_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getfilecoverage"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := getfilecoverage.NewQuery("not-a-uuid", uuid.NewString(), "a.go")

	require.ErrorIs(t, err, getfilecoverage.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesACaseFileThatIsNotAUuid(t *testing.T) {
	_, err := getfilecoverage.NewQuery(uuid.NewString(), "not-a-uuid", "a.go")

	require.ErrorIs(t, err, getfilecoverage.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "case file id")
}
