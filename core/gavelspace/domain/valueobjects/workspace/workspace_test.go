package workspace_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func planFor(t *testing.T, pattern string) analysisplan.Plan {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	scope, err := analysisplan.NewScope(parsed, nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	return plan
}

func policyOf(t *testing.T, layerName string) archpolicy.Policy {
	t.Helper()
	layer, err := archpolicy.NewLayer(layerName, []string{"//core/domain/..."})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, false)
	require.NoError(t, err)
	return policy
}

func TestNewKeepsWhatTheFileDeclares(t *testing.T) {
	core := projectvo.NewProjectID(uuid.New())
	server := valueobjects.NewServerConfig("https://gavel.example.com", "token")

	declared, err := workspace.New(server, []string{"remote", "ci"}, map[projectvo.ProjectID]analysisplan.Plan{core: planFor(t, "//core/...")})

	require.NoError(t, err)
	assert.Equal(t, server, declared.Server())
	assert.Equal(t, []string{"remote", "ci"}, declared.BazelConfigs())
	plan, found := declared.PlanOf(core)
	require.True(t, found)
	assert.Equal(t, "//core/...", plan.Scope().Pattern().String())
	_, found = declared.PlanOf(projectvo.NewProjectID(uuid.New()))
	assert.False(t, found)
}

func TestZeroWorkspaceDeclaresNothing(t *testing.T) {
	declared := workspace.Workspace{}

	assert.False(t, declared.Server().IsConfigured())
	assert.NotNil(t, declared.BazelConfigs())
	assert.Empty(t, declared.BazelConfigs())
	_, found := declared.PlanOf(projectvo.NewProjectID(uuid.New()))
	assert.False(t, found)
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
			_, err := workspace.New(valueobjects.ServerConfig{}, []string{"fine", testCase.config}, nil)

			require.Error(t, err)
			require.EqualError(t, err, testCase.message)
			require.ErrorIs(t, err, workspace.ErrInvalidBazelConfig)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewRejectsAPlanWithoutAProject(t *testing.T) {
	_, err := workspace.New(valueobjects.ServerConfig{}, nil, map[projectvo.ProjectID]analysisplan.Plan{{}: planFor(t, "//core/...")})

	require.ErrorIs(t, err, workspace.ErrInvalidWorkspace)
}

func TestWorkspaceCopiesWhatGoesInAndWhatComesOut(t *testing.T) {
	core := projectvo.NewProjectID(uuid.New())
	configs := []string{"remote"}
	plans := map[projectvo.ProjectID]analysisplan.Plan{core: planFor(t, "//core/...")}
	declared, err := workspace.New(valueobjects.ServerConfig{}, configs, plans)
	require.NoError(t, err)

	configs[0] = "tampered"
	delete(plans, core)
	declared.BazelConfigs()[0] = "tampered"

	assert.Equal(t, []string{"remote"}, declared.BazelConfigs())
	_, found := declared.PlanOf(core)
	assert.True(t, found)
}

func TestGovernedByReturnsACopyAndLeavesTheOriginal(t *testing.T) {
	core := projectvo.NewProjectID(uuid.New())
	declared, err := workspace.New(valueobjects.NewServerConfig("https://gavel.example.com", "t"), []string{"remote"}, map[projectvo.ProjectID]analysisplan.Plan{core: planFor(t, "//core/...")})
	require.NoError(t, err)

	governed := declared.GovernedBy(policyOf(t, "domain"))

	policy, isGoverned := governed.Architecture()
	require.True(t, isGoverned)
	assert.Len(t, policy.Layers(), 1)
	_, originalGoverned := declared.Architecture()
	assert.False(t, originalGoverned)
	assert.Equal(t, declared.Server(), governed.Server())
	assert.Equal(t, declared.BazelConfigs(), governed.BazelConfigs())
	_, found := governed.PlanOf(core)
	assert.True(t, found)
}

func TestGovernedByReplacesThePolicyInForce(t *testing.T) {
	declared := workspace.Workspace{}.GovernedBy(policyOf(t, "domain")).GovernedBy(policyOf(t, "application"))

	policy, isGoverned := declared.Architecture()

	require.True(t, isGoverned)
	assert.Equal(t, "application", policy.Layers()[0].Name())
}
