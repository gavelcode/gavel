package archconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/archconfig"
)

func TestNewPolicyLoaderShouldReturnNonNil(t *testing.T) {
	loader := archconfig.NewPolicyLoader()
	require.NotNil(t, loader)
}

func TestLoadPolicyShouldParsePolicyFromWorkspace(t *testing.T) {
	workspace := t.TempDir()
	gavelDir := filepath.Join(workspace, ".gavel")
	require.NoError(t, os.MkdirAll(gavelDir, 0o755))

	content := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
rules:
  - name: domain-purity
    source: domain
    deny: [application]
`)
	require.NoError(t, os.WriteFile(filepath.Join(gavelDir, "architecture.yml"), content, 0o644))

	loader := archconfig.NewPolicyLoader()
	policy, err := loader.LoadPolicy(workspace)
	require.NoError(t, err)

	assert.Len(t, policy.Layers(), 2)
	assert.Len(t, policy.DenyRules(), 1)
}

func TestLoadPolicyOfAWorkspaceThatDoesNotExistIsNoPolicy(t *testing.T) {
	loader := archconfig.NewPolicyLoader()
	_, err := loader.LoadPolicy("/nonexistent/workspace")
	require.Error(t, err)
	assert.ErrorIs(t, err, loadgavelspace.ErrNoArchPolicy)
}

func writePolicy(t *testing.T, content string) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "architecture.yml"), []byte(content), 0o644))
	return workspace
}

func TestLoadPolicyWithoutAFileIsNoPolicyNotAFailure(t *testing.T) {
	_, err := archconfig.NewPolicyLoader().LoadPolicy(t.TempDir())

	require.ErrorIs(t, err, loadgavelspace.ErrNoArchPolicy)
}

func TestLoadPolicyThatCannotBeUsedSaysWhy(t *testing.T) {
	cases := map[string]struct {
		content string
		reason  string
	}{
		"a rule that names a layer that does not exist": {"layers:\n  domain: [\"d/...\"]\nrules:\n  - name: r\n    source: domain\n    deny: [domein]\n", "domein"},
		"a file that is not yaml":                       {"layers: [unclosed", "parse architecture config"},
		"a misspelled layers key":                       {"layerz:\n  domain: [\"d/...\"]\n", "at least one layer"},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := archconfig.NewPolicyLoader().LoadPolicy(writePolicy(t, scenario.content))

			require.Error(t, err)
			require.NotErrorIs(t, err, loadgavelspace.ErrNoArchPolicy)
			assert.Contains(t, err.Error(), scenario.reason)
		})
	}
}

func TestVerifyIsSilentWithoutAFileOrWithAGoodOneAndSaysWhyOtherwise(t *testing.T) {
	good := writePolicy(t, "layers:\n  domain: [\"d/...\"]\n")
	bad := writePolicy(t, "layers: [unclosed")

	assert.Empty(t, archconfig.NewPolicyLoader().VerifyArchitecture(t.TempDir()))
	assert.Empty(t, archconfig.NewPolicyLoader().VerifyArchitecture(good))
	assert.Contains(t, archconfig.NewPolicyLoader().VerifyArchitecture(bad), "parse architecture config")
}
