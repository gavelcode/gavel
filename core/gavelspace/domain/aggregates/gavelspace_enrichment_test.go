package aggregates_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
)

func TestServerConfig_Empty(t *testing.T) {
	sc, err := valueobjects.NewServerConfig("", "")
	require.NoError(t, err)

	assert.False(t, sc.IsConfigured())
	assert.Equal(t, "", sc.URL())
}
