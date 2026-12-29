package archconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/infrastructure/archconfig"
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
	writeSource(t, workspace, "internal/domain/order.go")
	writeSource(t, workspace, "internal/application/use.go")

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
	assert.ErrorIs(t, err, loaddeclaration.ErrNoArchPolicy)
}

func writeSource(t *testing.T, workspace, relative string) {
	t.Helper()
	path := filepath.Join(workspace, filepath.FromSlash(relative))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
}

func writePolicy(t *testing.T, content string) string {
	t.Helper()
	workspace := t.TempDir()
	writeSource(t, workspace, "d/file.go")
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "architecture.yml"), []byte(content), 0o644))
	return workspace
}

func TestLoadPolicyWithoutAFileIsNoPolicyNotAFailure(t *testing.T) {
	_, err := archconfig.NewPolicyLoader().LoadPolicy(t.TempDir())

	require.ErrorIs(t, err, loaddeclaration.ErrNoArchPolicy)
}

func TestLoadPolicyThatCannotBeUsedSaysWhy(t *testing.T) {
	cases := map[string]struct {
		content string
		reason  string
	}{
		"a rule that names a layer that does not exist": {"layers:\n  domain: [\"d/...\"]\nrules:\n  - name: r\n    source: domain\n    deny: [domein]\n", "domein"},
		"a file that is not yaml":                       {"layers: [unclosed", "parse architecture config"},
		"a misspelled layers key":                       {"layerz:\n  domain: [\"d/...\"]\n", "layerz"},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := archconfig.NewPolicyLoader().LoadPolicy(writePolicy(t, scenario.content))

			require.Error(t, err)
			require.NotErrorIs(t, err, loaddeclaration.ErrNoArchPolicy)
			assert.Contains(t, err.Error(), scenario.reason)
		})
	}
}

func TestLoadPolicyOfALayerThatMatchesNoFolderIsAnErrorOfTheFile(t *testing.T) {
	workspace := writePolicy(t, "layers:\n  domain: [\"internal/domian/...\"]\n  other: [\"d/...\"]\n")

	_, err := archconfig.NewPolicyLoader().LoadPolicy(workspace)

	require.ErrorIs(t, err, archpolicy.ErrLayerWithoutFolder)
	require.NotErrorIs(t, err, loaddeclaration.ErrNoArchPolicy)
	assert.Contains(t, err.Error(), "domain (internal/domian/...)")
	assert.NotContains(t, err.Error(), "other (")
	assert.True(t, strings.HasSuffix(err.Error(), ": correct the pattern or take the layer out"), err.Error())
	assert.NotContains(t, err.Error(), workspace)
}

func TestLoadPolicyOfALayerThatIsALinkInsideTheRepositoryIsGood(t *testing.T) {
	workspace := writePolicy(t, "layers:\n  domain: [\"internal/domain/...\"]\n")
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "libs", "domain"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "libs", "domain", "a.go"), []byte("x"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "internal"), 0o755))
	require.NoError(t, os.Symlink("../libs/domain", filepath.Join(workspace, "internal", "domain")))

	policy, err := archconfig.NewPolicyLoader().LoadPolicy(workspace)

	require.NoError(t, err)
	assert.Len(t, policy.Layers(), 1)
}

func TestLoadPolicyDoesNotMindAFolderThatCannotBeReadWhenEveryLayerWasFound(t *testing.T) {
	workspace := writePolicy(t, "layers:\n  domain: [\"d/...\"]\n")
	blocked := filepath.Join(workspace, "a")
	require.NoError(t, os.MkdirAll(blocked, 0o755))
	require.NoError(t, os.Chmod(blocked, 0o000))
	t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })

	policy, err := archconfig.NewPolicyLoader().LoadPolicy(workspace)

	require.NoError(t, err)
	assert.Len(t, policy.Layers(), 1)
}

func TestLoadPolicyReturnsTheLibrariesOfTheAppliedPolicy(t *testing.T) {
	content := "layers:\n  domain: [\"d/...\"]\n  sql: [\"database/sql/...\"]\nrules:\n  - name: r\n    source: domain\n    deny: [sql]\n"

	policy, err := archconfig.NewPolicyLoader().LoadPolicy(writePolicy(t, content))

	require.NoError(t, err)
	assert.Equal(t, []string{"sql"}, policy.LibraryLayers())
}

func TestLoadPolicyOfAFolderThatCannotBeReadSaysSo(t *testing.T) {
	workspace := writePolicy(t, "layers:\n  zzz: [\"zzz/...\"]\n")
	blocked := filepath.Join(workspace, "b")
	require.NoError(t, os.MkdirAll(blocked, 0o755))
	require.NoError(t, os.Chmod(blocked, 0o000))
	t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })

	_, err := archconfig.NewPolicyLoader().LoadPolicy(workspace)

	require.Error(t, err)
	require.NotErrorIs(t, err, archpolicy.ErrLayerWithoutFolder)
	assert.Contains(t, err.Error(), `read folder "b"`)
}

func TestLoadPolicyOfAFolderThatCannotBeReadDoesNotTurnALayerIntoALibrary(t *testing.T) {
	content := "layers:\n  domain: [\"d/...\"]\n  sql: [\"database/sql/...\"]\nrules:\n  - name: r\n    source: domain\n    deny: [sql]\n"
	workspace := writePolicy(t, content)
	blocked := filepath.Join(workspace, "a")
	require.NoError(t, os.MkdirAll(blocked, 0o755))
	require.NoError(t, os.Chmod(blocked, 0o000))
	t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })

	_, err := archconfig.NewPolicyLoader().LoadPolicy(workspace)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `read folder "a"`)
}

func TestPolicyLoaderWritesThePolicyOfTheWorkspaceItLoads(t *testing.T) {
	workspace := t.TempDir()
	writeSource(t, workspace, "internal/domain/a.go")
	domain, err := archpolicy.NewLayer("domain", []string{"internal/domain/..."})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{domain}, nil, true)
	require.NoError(t, err)
	loader := archconfig.NewPolicyLoader()

	require.NoError(t, loader.Write(workspace, policy))
	loaded, err := loader.LoadPolicy(workspace)

	require.NoError(t, err)
	assert.Len(t, loaded.Layers(), 1)
}
