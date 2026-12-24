package searchprojects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/searchprojects"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := searchprojects.NewQuery("not-a-uuid", "core", 5)

	require.ErrorIs(t, err, searchprojects.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
