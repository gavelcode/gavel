package listfindings_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := listfindings.NewQuery("not-a-uuid", listfindings.Criteria{}, 10, 0)

	require.ErrorIs(t, err, listfindings.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
