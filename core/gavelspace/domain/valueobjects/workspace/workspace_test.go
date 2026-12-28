package workspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func policyOf(t *testing.T, layerName string) archpolicy.Policy {
	t.Helper()
	layer, err := archpolicy.NewLayer(layerName, []string{"//core/domain/..."})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, false)
	require.NoError(t, err)
	return policy
}

func serverOf(t *testing.T, address, token string) valueobjects.ServerConfig {
	t.Helper()
	server, err := valueobjects.NewServerConfig(address, token)
	require.NoError(t, err)
	return server
}

func TestNewKeepsWhatTheFileDeclares(t *testing.T) {
	server, err := valueobjects.NewServerConfig("https://gavel.example.com", "token")
	require.NoError(t, err)

	declared, err := workspace.New(server, []string{"remote", "ci"})

	require.NoError(t, err)
	assert.Equal(t, server, declared.Server())
	assert.Equal(t, []string{"remote", "ci"}, declared.BazelConfigs())
}

func TestZeroWorkspaceDeclaresNothing(t *testing.T) {
	declared := workspace.Workspace{}

	assert.False(t, declared.Server().IsConfigured())
	assert.NotNil(t, declared.BazelConfigs())
	assert.Empty(t, declared.BazelConfigs())
	_, governed := declared.Architecture()
	assert.False(t, governed)
}

func TestNewRejectsABazelConfigNameBazelCannotTake(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		message string
	}{
		{name: "empty", config: "", message: "invalid bazel config name: must not be empty"},
		{name: "space", config: "re mote", message: `invalid bazel config name: "re mote" must not contain whitespace or '='`},
		{name: "tab", config: "re\tmote", message: "invalid bazel config name: \"re\\tmote\" must not contain whitespace or '='"},
		{name: "equals", config: "a=b", message: `invalid bazel config name: "a=b" must not contain whitespace or '='`},
		{name: "dash", config: "-bad", message: `invalid bazel config name: "-bad" must not start with '-'`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := workspace.New(valueobjects.ServerConfig{}, []string{"fine", testCase.config})

			require.Error(t, err)
			require.EqualError(t, err, testCase.message)
			require.ErrorIs(t, err, workspace.ErrInvalidBazelConfig)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestWorkspaceCopiesWhatGoesInAndWhatComesOut(t *testing.T) {
	configs := []string{"remote"}
	declared, err := workspace.New(valueobjects.ServerConfig{}, configs)
	require.NoError(t, err)

	configs[0] = "tampered"
	declared.BazelConfigs()[0] = "tampered"

	assert.Equal(t, []string{"remote"}, declared.BazelConfigs())
}

func TestGovernedByReturnsACopyAndLeavesTheOriginal(t *testing.T) {
	declared, err := workspace.New(serverOf(t, "https://gavel.example.com", "t"), []string{"remote"})
	require.NoError(t, err)

	governed := declared.GovernedBy(policyOf(t, "domain"))

	policy, isGoverned := governed.Architecture()
	require.True(t, isGoverned)
	assert.Len(t, policy.Layers(), 1)
	_, originalGoverned := declared.Architecture()
	assert.False(t, originalGoverned)
	assert.Equal(t, declared.Server(), governed.Server())
	assert.Equal(t, declared.BazelConfigs(), governed.BazelConfigs())
}

func TestGovernedByReplacesThePolicyInForce(t *testing.T) {
	declared := workspace.Workspace{}.GovernedBy(policyOf(t, "domain")).GovernedBy(policyOf(t, "application"))

	policy, isGoverned := declared.Architecture()

	require.True(t, isGoverned)
	assert.Equal(t, "application", policy.Layers()[0].Name())
}
