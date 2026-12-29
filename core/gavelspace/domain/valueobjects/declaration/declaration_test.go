package declaration_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func bridge(t *testing.T, name, aspect string, flags ...string) analysisplan.Bridge {
	t.Helper()
	declared, err := analysisplan.NewBridge(name, aspect, "."+name+".sarif", flags)
	require.NoError(t, err)
	return declared
}

func project(t *testing.T, name string, selection map[string][]string, bridges ...analysisplan.Bridge) declaredproject.Project {
	t.Helper()
	pattern := projecttest.TargetPattern(t, "//"+name+"/...")
	scope, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, selection, bridges, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	declared, err := declaredproject.New(name, pattern, nil, nil, plan)
	require.NoError(t, err)
	return declared
}

func declare(t *testing.T, projects ...declaredproject.Project) (declaration.Declaration, error) {
	t.Helper()
	declared, err := declaration.New(projecttest.GavelspaceID(t, "mono"), gavelspacetest.Projects(t, projects...), workspace.Workspace{})
	if err != nil {
		return declaration.Declaration{}, fmt.Errorf("declare: %w", err)
	}
	return declared, nil
}

func mustDeclare(t *testing.T, projects ...declaredproject.Project) declaration.Declaration {
	t.Helper()
	declared, err := declare(t, projects...)
	require.NoError(t, err)
	return declared
}

func policy(t *testing.T) archpolicy.Policy {
	t.Helper()
	layer, err := archpolicy.NewLayer("domain", []string{"core/domain/..."})
	require.NoError(t, err)
	built, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, false)
	require.NoError(t, err)
	return built
}

var linter = map[string][]string{"go": {"golangci-lint"}}

func TestNewKeepsWhatWasDeclared(t *testing.T) {
	declared := mustDeclare(t, project(t, "api", linter), project(t, "web", linter))

	assert.Equal(t, "mono", declared.Name().String())
	assert.Len(t, declared.Projects().List(), 2)
	_, governed := declared.Workspace().Architecture()
	assert.False(t, governed)
}

func TestNewRefusesNoProjects(t *testing.T) {
	_, err := declare(t)

	require.ErrorIs(t, err, declaration.ErrInvalidDeclaration)
	assert.Contains(t, err.Error(), "must define at least one project")
}

func TestNewRefusesOneBridgeNameGivenToTwoAspects(t *testing.T) {
	one := bridge(t, "shared", "//t:one.bzl%one")
	two := bridge(t, "shared", "//t:two.bzl%two")

	_, err := declare(t, project(t, "a", linter, one), project(t, "b", linter, two))

	require.ErrorIs(t, err, declaration.ErrInvalidDeclaration)
	assert.Contains(t, err.Error(), `bridge "shared" is declared with different aspects or build_flags in different projects; give them distinct names`)
}

func TestNewRefusesOneBridgeNameGivenToTwoSetsOfBuildFlags(t *testing.T) {
	one := bridge(t, "shared", "//t:one.bzl%one", "--a")
	two := bridge(t, "shared", "//t:one.bzl%one", "--b")

	_, err := declare(t, project(t, "a", linter, one), project(t, "b", linter, two))

	require.ErrorIs(t, err, declaration.ErrInvalidDeclaration)
}

func TestNewAcceptsTheSameBridgeInTwoProjects(t *testing.T) {
	one := bridge(t, "shared", "//t:one.bzl%one", "--a")

	_, err := declare(t, project(t, "a", linter, one), project(t, "b", linter, one))

	require.NoError(t, err)
}

func TestNewAcceptsDifferentBridgesWithDifferentNames(t *testing.T) {
	_, err := declare(t,
		project(t, "a", linter, bridge(t, "one", "//t:one.bzl%one")),
		project(t, "b", linter, bridge(t, "two", "//t:two.bzl%two")))

	require.NoError(t, err)
}

func TestOnlyKeepsTheProjectAskedFor(t *testing.T) {
	declared := mustDeclare(t, project(t, "api", linter), project(t, "web", linter))

	only, found := declared.Only("web")

	require.True(t, found)
	require.Len(t, only.Projects().List(), 1)
	assert.Equal(t, "web", only.Projects().List()[0].Name())
	assert.Equal(t, declared.Name(), only.Name())
	assert.Len(t, declared.Projects().List(), 2)
}

func TestOnlyOfAProjectThatIsNotDeclaredIsNotFound(t *testing.T) {
	declared := mustDeclare(t, project(t, "api", linter))

	_, found := declared.Only("web")

	assert.False(t, found)
}

func TestGovernedByKeepsThePolicyAndLeavesTheOriginalAlone(t *testing.T) {
	declared := mustDeclare(t, project(t, "api", linter))

	governed := declared.GovernedBy(policy(t))

	_, has := governed.Workspace().Architecture()
	assert.True(t, has)
	_, hadBefore := declared.Workspace().Architecture()
	assert.False(t, hadBefore)
	assert.Equal(t, declared.Projects().List(), governed.Projects().List())
}

func TestLackingArchitectureIsNothingWhenNobodySelectsAToolThatReadsIt(t *testing.T) {
	declared := mustDeclare(t, project(t, "api", linter))

	_, lacking := declared.LackingArchitecture()

	assert.False(t, lacking)
}

func TestLackingArchitectureIsNothingWhenTheDeclarationIsGoverned(t *testing.T) {
	declared := mustDeclare(t, project(t, "api", map[string][]string{"go": {"archtest"}})).GovernedBy(policy(t))

	_, lacking := declared.LackingArchitecture()

	assert.False(t, lacking)
}

func TestLackingArchitectureSaysWhichProjectsSelectWhichTools(t *testing.T) {
	tests := map[string]struct {
		projects []declaredproject.Project
		tools    []string
		names    []string
		sentence string
		takeOut  string
	}{
		"oneProjectOneTool": {
			projects: []declaredproject.Project{project(t, "api", map[string][]string{"go": {"golangci-lint", "archtest"}})},
			tools:    []string{"archtest"},
			names:    []string{"api"},
			sentence: `project "api" selects archtest`,
			takeOut:  "take archtest out of its tooling",
		},
		"oneProjectTwoTools": {
			projects: []declaredproject.Project{project(t, "api", map[string][]string{"go": {"dddcheck", "archtest"}})},
			tools:    []string{"archtest", "dddcheck"},
			names:    []string{"api"},
			sentence: `project "api" selects archtest and dddcheck`,
			takeOut:  "take archtest and dddcheck out of its tooling",
		},
		"manyProjects": {
			projects: []declaredproject.Project{
				project(t, "a", map[string][]string{"go": {"archtest"}}),
				project(t, "linted", linter),
				project(t, "b", map[string][]string{"java": {"archtest"}}),
			},
			tools:    []string{"archtest"},
			names:    []string{"a", "b"},
			sentence: `projects "a", "b" select archtest`,
			takeOut:  "take archtest out of their tooling",
		},
	}
	for name, tcase := range tests {
		t.Run(name, func(t *testing.T) {
			need, lacking := mustDeclare(t, tcase.projects...).LackingArchitecture()

			require.True(t, lacking)
			assert.Equal(t, tcase.tools, need.Tools())
			assert.Equal(t, tcase.names, need.Projects())
			assert.Equal(t, tcase.sentence, need.Sentence())
			assert.Equal(t, tcase.takeOut, need.TakeOut())
		})
	}
}

func TestNeedingArchitectureSaysTheLanguagesThatSelectToolsReadingIt(t *testing.T) {
	declared := mustDeclare(t,
		project(t, "api", map[string][]string{"java": {"archtest"}, "go": {"golangci-lint"}}),
		project(t, "web", map[string][]string{"go": {"dddcheck"}}))

	need := declared.NeedingArchitecture()

	assert.Equal(t, []string{"go", "java"}, need.Languages())
	assert.Equal(t, []string{"archtest", "dddcheck"}, need.Tools())
}

func TestNeedingArchitectureIsEmptyWhenNobodySelectsAToolThatReadsIt(t *testing.T) {
	need := mustDeclare(t, project(t, "api", linter)).NeedingArchitecture()

	assert.True(t, need.IsEmpty())
}

func TestNeedingArchitectureDoesNotDependOnTheDeclarationBeingGoverned(t *testing.T) {
	need := mustDeclare(t, project(t, "api", map[string][]string{"go": {"archtest"}})).GovernedBy(policy(t)).NeedingArchitecture()

	assert.False(t, need.IsEmpty())
}

func TestSelectionJoinsTheToolsOfTheProjectsPerLanguageWithoutRepeats(t *testing.T) {
	declared := mustDeclare(t,
		project(t, "api", map[string][]string{"java": {"pmd"}, "go": {"golangci-lint"}}),
		project(t, "web", map[string][]string{"typescript": {"eslint"}, "go": {"golangci-lint", "archtest"}}))

	assert.Equal(t, map[string][]string{"go": {"golangci-lint", "archtest"}, "java": {"pmd"}, "typescript": {"eslint"}}, declared.Selection())
}
