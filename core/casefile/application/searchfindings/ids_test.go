package searchfindings_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := searchfindings.NewQuery("not-a-uuid", "core", 5)

	require.ErrorIs(t, err, searchfindings.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
