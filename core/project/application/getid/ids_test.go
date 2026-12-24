package getid_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/getid"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := getid.NewQuery("not-a-uuid", "core")

	require.ErrorIs(t, err, getid.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
