package archconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/archconfig"
)

func policyWith(t *testing.T, layers map[string][]string, order []string, rules [][3]any, cycles bool) archpolicy.Policy {
	t.Helper()
	built := make([]archpolicy.Layer, 0, len(order))
	for _, name := range order {
		layer, err := archpolicy.NewLayer(name, layers[name])
		require.NoError(t, err)
		built = append(built, layer)
	}
	denies := make([]archpolicy.DenyRule, 0, len(rules))
	for _, spec := range rules {
		rule, err := archpolicy.NewDenyRule(spec[0].(string), spec[1].(string), spec[2].([]string))
		require.NoError(t, err)
		denies = append(denies, rule)
	}
	policy, err := archpolicy.NewPolicy(built, denies, cycles)
	require.NoError(t, err)
	return policy
}

func starterLike(t *testing.T) archpolicy.Policy {
	t.Helper()
	return policyWith(t,
		map[string][]string{
			"domain":         {"internal/domain/..."},
			"application":    {"internal/application/...", "pkg/application/..."},
			"infrastructure": {"internal/infrastructure/..."},
		},
		[]string{"domain", "application", "infrastructure"},
		[][3]any{
			{"domain-imports-nothing", "domain", []string{"application", "infrastructure"}},
			{"application-imports-domain-only", "application", []string{"infrastructure"}},
		},
		true)
}

func readArchitecture(t *testing.T, workspace string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workspace, ".gavel", "architecture.yml"))
	require.NoError(t, err)
	return string(data)
}

func TestWrite_UsesTheLayoutOfTheStarterFile(t *testing.T) {
	workspace := t.TempDir()

	require.NoError(t, archconfig.Write(workspace, starterLike(t)))

	assert.Equal(t, `layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/...", "pkg/application/..."]
  infrastructure: ["internal/infrastructure/..."]

rules:
  - name: domain-imports-nothing
    source: domain
    deny: [application, infrastructure]

  - name: application-imports-domain-only
    source: application
    deny: [infrastructure]

detect_cycles: true
`, readArchitecture(t, workspace))
}

func TestWrite_CreatesTheGavelFolder(t *testing.T) {
	workspace := t.TempDir()

	require.NoError(t, archconfig.Write(workspace, starterLike(t)))

	info, err := os.Stat(filepath.Join(workspace, ".gavel"))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestWrite_WithoutRulesNorCyclesWritesOnlyTheLayers(t *testing.T) {
	workspace := t.TempDir()
	policy := policyWith(t, map[string][]string{"domain": {"d/..."}}, []string{"domain"}, nil, false)

	require.NoError(t, archconfig.Write(workspace, policy))

	assert.Equal(t, "layers:\n  domain: [\"d/...\"]\n", readArchitecture(t, workspace))
}

func TestWrite_TheFileParsesAsTheSamePolicy(t *testing.T) {
	workspace := t.TempDir()
	written := starterLike(t)
	require.NoError(t, archconfig.Write(workspace, written))

	parsed, err := archconfig.ParseFile(filepath.Join(workspace, ".gavel", "architecture.yml"))

	require.NoError(t, err)
	assert.Equal(t, sortedLayers(written), sortedLayers(parsed))
	assert.Equal(t, written.DenyRules(), parsed.DenyRules())
	assert.Equal(t, written.DetectCycles(), parsed.DetectCycles())
}

func sortedLayers(policy archpolicy.Policy) map[string][]string {
	layers := make(map[string][]string)
	for _, layer := range policy.Layers() {
		layers[layer.Name()] = layer.Patterns()
	}
	return layers
}

func TestWrite_StringsThatNeedQuotingSurviveTheRoundTrip(t *testing.T) {
	workspace := t.TempDir()
	names := []string{"yes", "123", "a: b", "with space", "quote\"inside", "# not a comment", "ünï", "null", "-dash", "x,y"}
	layers := make(map[string][]string, len(names))
	for _, name := range names {
		layers[name] = []string{name + "/..."}
	}
	layers["plain"] = []string{"p/\"q\"/...", "back\\slash/...", "tab\there/...", "{braces}/...", "[brackets]/..."}
	order := append([]string{"plain"}, names...)
	rules := [][3]any{{"rule: one", "plain", names}}
	written := policyWith(t, layers, order, rules, true)

	require.NoError(t, archconfig.Write(workspace, written))
	parsed, err := archconfig.ParseFile(filepath.Join(workspace, ".gavel", "architecture.yml"))

	require.NoError(t, err)
	assert.Equal(t, sortedLayers(written), sortedLayers(parsed))
	assert.Equal(t, written.DenyRules(), parsed.DenyRules())
}

func TestWrite_ReportsAWorkspaceThatCannotBeWrittenTo(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(workspace, []byte("x"), 0o644))

	err := archconfig.Write(workspace, starterLike(t))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "architecture")
}
