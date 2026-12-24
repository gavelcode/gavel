package getbykey_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/getbykey"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := getbykey.NewQuery("not-a-uuid", "core")

	require.ErrorIs(t, err, getbykey.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
