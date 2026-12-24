package getsummaries_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/getsummaries"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := getsummaries.NewQuery("not-a-uuid", nil)

	require.ErrorIs(t, err, getsummaries.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewQueryRefusesAProjectThatIsNotAUuid(t *testing.T) {
	_, err := getsummaries.NewQuery(uuid.NewString(), []string{uuid.NewString(), "not-a-uuid"})

	require.ErrorIs(t, err, getsummaries.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "project id")
}
