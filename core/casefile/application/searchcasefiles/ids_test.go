package searchcasefiles_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := searchcasefiles.NewQuery("not-a-uuid", "core", 5)

	require.ErrorIs(t, err, searchcasefiles.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
