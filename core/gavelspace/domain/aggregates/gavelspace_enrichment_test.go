package aggregates_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
)

func TestGavelspace_ServerConfig(t *testing.T) {
	gspace, err := aggregates.NewGavelspace(testTenant, gavelspacetest.ID(t, "myrepo"))
	require.NoError(t, err)

	assert.False(t, gspace.ServerConfig().IsConfigured())

	gspace.SetServerConfig(valueobjects.NewServerConfig("https://gavel.example.com", "tok"))

	assert.True(t, gspace.ServerConfig().IsConfigured())
	assert.Equal(t, "https://gavel.example.com", gspace.ServerConfig().URL())
	assert.Equal(t, "tok", gspace.ServerConfig().Token())
}

func TestGavelspace_BazelConfigs(t *testing.T) {
	gspace, err := aggregates.NewGavelspace(testTenant, gavelspacetest.ID(t, "myrepo"))
	require.NoError(t, err)

	assert.Empty(t, gspace.BazelConfigs())

	gspace.SetBazelConfigs([]string{"remote", "ci"})

	assert.Equal(t, []string{"remote", "ci"}, gspace.BazelConfigs())
}

func TestGavelspace_BazelConfigsDefensiveCopy(t *testing.T) {
	gspace, err := aggregates.NewGavelspace(testTenant, gavelspacetest.ID(t, "myrepo"))
	require.NoError(t, err)

	input := []string{"remote"}
	gspace.SetBazelConfigs(input)
	input[0] = "mutated"

	assert.Equal(t, []string{"remote"}, gspace.BazelConfigs())

	returned := gspace.BazelConfigs()
	returned[0] = "mutated"

	assert.Equal(t, []string{"remote"}, gspace.BazelConfigs())
}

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
