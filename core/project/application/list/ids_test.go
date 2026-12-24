package list_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/list"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := list.NewQuery("not-a-uuid", 10, 0)

	require.ErrorIs(t, err, list.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
