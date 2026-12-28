package judgeworkspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

func TestBridgeSpecsMapsProjectBridgesToCollectSpecs(t *testing.T) {
	project := declaredworkspace.Project{Bridges: []declaredworkspace.Bridge{
		{Name: "shellcheck", Aspect: "//t:s.bzl%s", SARIFSuffix: ".shellcheck.sarif", BuildFlags: []string{"--f"}},
	}}

	specs := judgeworkspace.BridgeSpecs(project)

	require.Len(t, specs, 1)
	assert.Equal(t, "shellcheck", specs[0].Name)
	assert.Equal(t, "//t:s.bzl%s", specs[0].Aspect)
	assert.Equal(t, ".shellcheck.sarif", specs[0].SARIFSuffix)
	assert.Equal(t, []string{"--f"}, specs[0].BuildFlags)
}
