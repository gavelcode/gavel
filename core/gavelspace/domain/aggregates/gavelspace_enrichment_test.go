package aggregates_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
)

func TestCoverageOptions(t *testing.T) {
	opts := valueobjects.NewCoverageOptions("small,medium", "-docker", "//core[/:]")

	assert.Equal(t, "small,medium", opts.TestSizeFilters())
	assert.Equal(t, "-docker", opts.TestTagFilters())
	assert.Equal(t, "//core[/:]", opts.InstrumentationFilter())
}

func TestServerConfig_Empty(t *testing.T) {
	sc := valueobjects.NewServerConfig("", "")

	assert.False(t, sc.IsConfigured())
	assert.Equal(t, "", sc.URL())
}
