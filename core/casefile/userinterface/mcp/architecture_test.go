package mcp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadArchitecture_WithPolicy(t *testing.T) {
	archJSON := `{
		"projects": [],
		"architecture": {
			"layers": [
				{"name": "domain", "patterns": ["core/domain/..."]},
				{"name": "application", "patterns": ["core/application/..."]}
			],
			"deny_rules": [
				{"name": "domain-isolation", "source": "domain", "deny": ["application", "infrastructure"]}
			]
		}
	}`
	cli := fakeCLI(t, archJSON)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "Architecture Policy")
	assert.Contains(t, text, "domain")
	assert.Contains(t, text, "core/domain/...")
	assert.Contains(t, text, "application")
	assert.Contains(t, text, "domain-isolation")
	assert.Contains(t, text, "cannot import")
}

func TestReadArchitecture_NoPolicy(t *testing.T) {
	cli := fakeCLI(t, `{"projects": []}`)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "No architecture policy")
}

func TestReadArchitecture_APolicyThatCannotBeReadIsNotTheAbsenceOfOne(t *testing.T) {
	cli := fakeCLI(t, `{"projects": [], "architecture_error": "parse architecture config: rule r: unknown layer \"domein\"", "architecture_stops": "gavel judge does not run until it is fixed"}`)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, ".gavel/architecture.yml cannot be used: parse architecture config: rule r: unknown layer \"domein\". gavel judge does not run until it is fixed.")
	assert.NotContains(t, text, "a quality gate with an architecture rule fails")
	assert.NotContains(t, text, "No architecture policy")
	assert.NotContains(t, text, "Create .gavel/architecture.yml")
}

func TestReadArchitecture_SaysWhichProjectsTheFileThatCannotBeUsedStops(t *testing.T) {
	cli := fakeCLI(t, `{"projects": [{"name": "api"}, {"name": "web"}], "unjudgeable_projects": ["api"], "architecture_error": "it does not exist, and project \"api\" selects archtest", "architecture_stops": "gavel judge does not run for api until it is fixed, nor without --project; the other projects can be judged one at a time with --project"}`)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "gavel judge does not run for api until it is fixed, nor without --project")
	assert.Contains(t, text, "the other projects can be judged one at a time with --project")
}

func TestReadArchitecture_SaysThatEveryProjectIsStopped(t *testing.T) {
	cli := fakeCLI(t, `{"projects": [{"name": "api"}], "unjudgeable_projects": ["api"], "architecture_error": "parse error", "architecture_stops": "gavel judge does not run for any project until it is fixed"}`)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "gavel judge does not run for any project until it is fixed")
}

func TestReadArchitecture_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := readArchitecture(context.Background(), cli)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run gavel projects")
}

func TestReadArchitecture_InvalidJSON(t *testing.T) {
	cli := fakeCLI(t, "not valid json")
	_, err := readArchitecture(context.Background(), cli)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not valid json")
	assert.NotContains(t, err.Error(), "invalid character")
}

func TestReadArchitecture_SaysThatCirclesAreLookedForWhenDetectCyclesIsOn(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[],"architecture":{"layers":[{"name":"domain","patterns":["core/domain/..."]}],"deny_rules":[],"detect_cycles":true}}`)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "## Cycles")
	assert.Contains(t, text, "Layers may not depend on one another in a circle (detect_cycles).")
	assert.NotContains(t, text, "not checked")
}

func TestReadArchitecture_SaysThatCirclesAreNotCheckedWhenDetectCyclesIsOff(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[],"architecture":{"layers":[{"name":"domain","patterns":["core/domain/..."]}],"deny_rules":[],"detect_cycles":false}}`)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "Circles between layers are not checked (detect_cycles is off).")
	assert.NotContains(t, text, "## Cycles")
}

func TestReadArchitecture_ALibraryLayerSaysItIsOutsideTheRepository(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[],"architecture":{"layers":[{"name":"domain","patterns":["core/domain/..."]},{"name":"spring","patterns":["org/springframework/..."],"library":true}],"deny_rules":[]}}`)

	result, err := readArchitecture(context.Background(), cli)

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "  spring: org/springframework/... (a library, outside the repository)\n")
	assert.Contains(t, text, "  domain: core/domain/...\n")
}
