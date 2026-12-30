package archconfig_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/workspace/infrastructure/archconfig"
)

func TestParseShouldProducePolicyFromV2Config(t *testing.T) {
	data := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
  infrastructure: ["internal/infrastructure/..."]
rules:
  - name: domain-imports-nothing
    source: domain
    deny: [application, infrastructure]
detect_cycles: true
`)

	policy, err := archconfig.Parse(data)
	require.NoError(t, err)

	assert.Len(t, policy.Layers(), 3)
	assert.Len(t, policy.DenyRules(), 1)
	assert.True(t, policy.DetectCycles())

	rule := policy.DenyRules()[0]
	assert.Equal(t, "domain-imports-nothing", rule.Name())
	assert.Equal(t, "domain", rule.Source())
	assert.Equal(t, []string{"application", "infrastructure"}, rule.Deny())
}

func TestParseShouldProducePolicyFromV1Config(t *testing.T) {
	data := []byte(`
version: 1
module: github.com/example/repo
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
rules:
  - name: domain-purity
    source: domain
    deny: [application]
generic:
  no_circular_deps: true
`)

	policy, err := archconfig.Parse(data)
	require.NoError(t, err)

	assert.Len(t, policy.Layers(), 2)
	assert.Len(t, policy.DenyRules(), 1)
	assert.True(t, policy.DetectCycles())
}

func TestParseShouldAcceptPolicyWithoutRules(t *testing.T) {
	data := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
`)

	policy, err := archconfig.Parse(data)
	require.NoError(t, err)

	assert.Len(t, policy.Layers(), 2)
	assert.Empty(t, policy.DenyRules())
	assert.False(t, policy.DetectCycles())
}

func TestParseShouldRejectEmptyLayers(t *testing.T) {
	data := []byte(`
layers: {}
`)

	_, err := archconfig.Parse(data)
	require.Error(t, err)
	require.ErrorIs(t, err, archconfig.ErrParseConfig,
		"empty layers must classify as ErrParseConfig")
}

func TestParseShouldRejectRuleReferencingUnknownLayer(t *testing.T) {
	data := []byte(`
layers:
  domain: ["internal/domain/..."]
rules:
  - name: bad-rule
    source: nonexistent
    deny: [domain]
`)

	_, err := archconfig.Parse(data)
	require.Error(t, err)
	require.ErrorIs(t, err, archconfig.ErrParseConfig,
		"unknown layer reference must classify as ErrParseConfig")
}

func TestParseShouldRejectInvalidYAML(t *testing.T) {
	data := []byte(`{{{invalid`)

	_, err := archconfig.Parse(data)
	assert.Error(t, err)
}

func TestParseShouldSupportMultiplePatterns(t *testing.T) {
	data := []byte(`
layers:
  domain:
    - "internal/domain/..."
    - "pkg/domain/..."
  application: ["internal/application/..."]
`)

	policy, err := archconfig.Parse(data)
	require.NoError(t, err)

	for _, l := range policy.Layers() {
		if l.Name() == "domain" {
			assert.Len(t, l.Patterns(), 2)
			return
		}
	}
	t.Fatal("domain layer not found")
}

func TestParseShouldSupportMultipleRules(t *testing.T) {
	data := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
  infrastructure: ["internal/infrastructure/..."]
rules:
  - name: domain-purity
    source: domain
    deny: [application, infrastructure]
  - name: app-no-infra
    source: application
    deny: [infrastructure]
`)

	policy, err := archconfig.Parse(data)
	require.NoError(t, err)

	assert.Len(t, policy.DenyRules(), 2)
}

func TestParseInvalidYAMLReturnsParseConfigError(t *testing.T) {
	_, err := archconfig.Parse([]byte(`{invalid yaml`))
	require.Error(t, err)
	require.ErrorIs(t, err, archconfig.ErrParseConfig)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestParseFileShouldParsePolicyFromValidFile(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/architecture.yml"
	content := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
rules:
  - name: domain-purity
    source: domain
    deny: [application]
`)
	require.NoError(t, os.WriteFile(path, content, 0o644))

	policy, err := archconfig.ParseFile(path)
	require.NoError(t, err)

	assert.Len(t, policy.Layers(), 2)
	assert.Len(t, policy.DenyRules(), 1)
}

func TestParseFileShouldReturnReadConfigErrorForNonExistentFile(t *testing.T) {
	_, err := archconfig.ParseFile("/nonexistent/path/architecture.yml")
	require.Error(t, err)
	assert.ErrorIs(t, err, archconfig.ErrReadConfig)
}

func TestParseShouldRejectLayerWithEmptyPatterns(t *testing.T) {
	data := []byte(`
layers:
  domain: []
  application: ["internal/application/..."]
rules:
  - name: domain-purity
    source: domain
    deny: [application]
`)

	_, err := archconfig.Parse(data)
	require.Error(t, err)
	assert.ErrorIs(t, err, archconfig.ErrParseConfig)
}

func TestParseShouldRejectLayerWithEmptyName(t *testing.T) {
	data := []byte(`
layers:
  "": ["internal/domain/..."]
  application: ["internal/application/..."]
`)

	_, err := archconfig.Parse(data)
	require.Error(t, err)
	assert.ErrorIs(t, err, archconfig.ErrParseConfig)
}

func TestParseShouldRejectRuleWithEmptyName(t *testing.T) {
	data := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
rules:
  - name: ""
    source: domain
    deny: [application]
`)

	_, err := archconfig.Parse(data)
	require.Error(t, err)
	assert.ErrorIs(t, err, archconfig.ErrParseConfig)
}

func TestParseShouldRejectRuleWithEmptySource(t *testing.T) {
	data := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
rules:
  - name: domain-purity
    source: ""
    deny: [application]
`)

	_, err := archconfig.Parse(data)
	require.Error(t, err)
	assert.ErrorIs(t, err, archconfig.ErrParseConfig)
}

func TestParseShouldRejectRuleWithEmptyDenyList(t *testing.T) {
	data := []byte(`
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
rules:
  - name: domain-purity
    source: domain
    deny: []
`)

	_, err := archconfig.Parse(data)
	require.Error(t, err)
	assert.ErrorIs(t, err, archconfig.ErrParseConfig)
}

func TestParseRefusesAKeyThatNobodyReads(t *testing.T) {
	cases := map[string]string{
		"a misspelled rules key":       "layers:\n  domain: [\"d/...\"]\ndeny_rules:\n  - name: r\n    source: domain\n    deny: [domain]\n",
		"a misspelled detect key":      "layers:\n  domain: [\"d/...\"]\ndetect_cycle: true\n",
		"an unknown key inside a rule": "layers:\n  domain: [\"d/...\"]\n  app: [\"a/...\"]\nrules:\n  - name: r\n    source: domain\n    deny: [app]\n    denies: [app]\n",
		"an unknown key in generic":    "layers:\n  domain: [\"d/...\"]\ngeneric:\n  no_cycles: true\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := archconfig.Parse([]byte(content))
			require.ErrorIs(t, err, archconfig.ErrParseConfig)
		})
	}
}

func TestParseLeavesTheDDDSectionToItsOwnChecker(t *testing.T) {
	policy, err := archconfig.Parse([]byte("layers:\n  domain: [\"d/...\"]\nddd:\n  anything: [1, 2]\n"))
	require.NoError(t, err)
	assert.Len(t, policy.Layers(), 1)
}

func TestParseGivesTheLayersInTheOrderOfTheirNames(t *testing.T) {
	data := []byte("layers:\n  zeta: [\"z/...\"]\n  alpha: [\"a/...\"]\n  mid: [\"m/...\"]\n  beta: [\"b/...\"]\n")

	for run := 0; run < 50; run++ {
		policy, err := archconfig.Parse(data)
		require.NoError(t, err)

		names := make([]string, 0, 4)
		for _, layer := range policy.Layers() {
			names = append(names, layer.Name())
		}
		require.Equal(t, []string{"alpha", "beta", "mid", "zeta"}, names)
	}
}

func TestParseShouldRefuseASecondYAMLDocument(t *testing.T) {
	data := []byte("layers:\n  domain: [\"internal/domain/...\"]\n---\nlayers:\n  other: [\"x/...\"]\n")

	_, err := archconfig.Parse(data)

	require.ErrorIs(t, err, archconfig.ErrParseConfig)
	assert.Contains(t, err.Error(), "second YAML document")
}

func TestParseShouldAcceptAFileThatStartsWithTheDocumentMarker(t *testing.T) {
	_, err := archconfig.Parse([]byte("---\nlayers:\n  domain: [\"internal/domain/...\"]\n"))

	require.NoError(t, err)
}

func TestParseAMisspelledKeySaysTheLineAndTheKey(t *testing.T) {
	_, err := archconfig.Parse([]byte("layrs:\n  domain: [\"internal/domain/...\"]\n"))

	require.ErrorIs(t, err, archconfig.ErrParseConfig)
	assert.Contains(t, err.Error(), `line 1: the key "layrs" is not one this file knows`)
	assert.NotContains(t, err.Error(), "configDTO")
}

func TestParseAnEmptyFileIsAnEmptyFile(t *testing.T) {
	_, err := archconfig.Parse([]byte(""))

	require.ErrorIs(t, err, archconfig.ErrParseConfig)
	assert.Contains(t, err.Error(), "the file is empty")
}

func TestParseRefusesATokenWrittenAnywhere(t *testing.T) {
	const written = "gav_Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3Ab3x"
	for name, text := range map[string]string{
		"a layer":     "layers:\n  " + written + ": [\"a/...\"]\nrules: []\n",
		"a rule name": "layers:\n  domain: [\"a/...\"]\nrules:\n  - name: " + written + "\n    source: domain\n    deny: [domain]\n",
		"a denied":    "layers:\n  domain: [\"a/...\"]\nrules:\n  - name: r\n    source: domain\n    deny: [" + written + "]\n",
		"a comment":   "# " + written + "\nlayers:\n  domain: [\"a/...\"]\n",
	} {
		_, err := archconfig.Parse([]byte(text))

		require.Error(t, err, name)
		require.ErrorIs(t, err, archconfig.ErrParseConfig, name)
		assert.NotContains(t, err.Error(), "Ab3Ab3", name)
		assert.Contains(t, err.Error(), "GAVEL_TOKEN", name)
	}
}
