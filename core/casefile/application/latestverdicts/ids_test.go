package latestverdicts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
)

func TestNewQueryRefusesATenantThatIsNotAUuid(t *testing.T) {
	_, err := latestverdicts.NewQuery("not-a-uuid", nil, false)

	require.ErrorIs(t, err, latestverdicts.ErrInvalidQuery)
	assert.Contains(t, err.Error(), "tenant id")
}
