package declaredproject_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

func planOf(t *testing.T, pattern string) analysisplan.Plan {
	t.Helper()
	scope, err := projectvo.NewScope(projecttest.TargetPattern(t, pattern), nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	return plan
}

func declare(t *testing.T, name, pattern string) declaredproject.Project {
	t.Helper()
	project, err := declaredproject.New(name, projecttest.TargetPattern(t, pattern), nil, nil, planOf(t, pattern))
	require.NoError(t, err)
	return project
}

func TestNewKeepsWhatWasDeclared(t *testing.T) {
	eighty := 80.0
	rule := declaredproject.CoverageRule(&eighty, nil)
	plan := planOf(t, "//web/...")

	project, err := declaredproject.New("Web App", projecttest.TargetPattern(t, "//web/..."), []string{"go", "typescript"}, []declaredproject.GateRule{rule}, plan, declaredproject.FollowingBranch("develop"))

	require.NoError(t, err)
	assert.Equal(t, "Web App", project.Name())
	assert.Equal(t, "//web/...", project.Pattern().String())
	branch, declared := project.DefaultBranch()
	assert.True(t, declared)
	assert.Equal(t, "develop", branch)
	assert.Equal(t, []string{"go", "typescript"}, project.Languages())
	require.Len(t, project.Gate(), 1)
	assert.Equal(t, declaredproject.KindCoverage, project.Gate()[0].Kind())
	assert.Equal(t, "//web/...", project.Plan().Scope().Pattern().String())
}

func TestAProjectThatDeclaresNoBranchSaysSo(t *testing.T) {
	project := declare(t, "web", "//web/...")

	branch, declared := project.DefaultBranch()

	assert.False(t, declared)
	assert.Empty(t, branch)
}

func TestABlankBranchIsStillADeclaredBranch(t *testing.T) {
	project, err := declaredproject.New("web", projecttest.TargetPattern(t, "//web/..."), nil, nil, planOf(t, "//web/..."), declaredproject.FollowingBranch(""))
	require.NoError(t, err)

	branch, declared := project.DefaultBranch()

	assert.True(t, declared)
	assert.Empty(t, branch)
}

func TestNewRejectsAProjectWithoutPattern(t *testing.T) {
	_, err := declaredproject.New("web", projecttestZeroPattern(), nil, nil, analysisplan.Plan{})

	require.Error(t, err)
	assert.ErrorIs(t, err, declaredproject.ErrInvalidDeclaration)
}

func TestKeyIsTheNameInLowercaseWithHyphens(t *testing.T) {
	tests := map[string]string{
		"web":          "web",
		"Web App":      "web-app",
		"my_service":   "my-service",
		"  Edge  ":     "edge",
		"API v2!":      "api-v2",
		"--dashes--":   "dashes",
		"!!!":          "",
		"Ünïcode Name": "ncode-name",
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			project := declare(t, name, "//x/...")

			assert.Equal(t, want, project.Key())
		})
	}
}

func TestAKeyNeedsALetterFromAToZOrADigit(t *testing.T) {
	for _, name := range []string{"!!!", "Сервис", "---", "_"} {
		err := declare(t, name, "//x/...").KeyProblem()

		require.ErrorIs(t, err, declaredproject.ErrNameWithoutKey, name)
		assert.Equal(t, "needs at least one letter from a to z or a digit", err.Error())
	}
}

func TestANameWithAKeyHasNoKeyProblem(t *testing.T) {
	for _, name := range []string{"web", "Сервис 2", "API v2!"} {
		assert.NoError(t, declare(t, name, "//x/...").KeyProblem(), name)
	}
}

func TestABlankNameIsNotAKeyProblem(t *testing.T) {
	assert.NoError(t, declare(t, "   ", "//x/...").KeyProblem())
}

func TestLanguagesAndGateAreCopies(t *testing.T) {
	languages := []string{"go"}
	project, err := declaredproject.New("web", projecttest.TargetPattern(t, "//web/..."), languages, nil, planOf(t, "//web/..."))
	require.NoError(t, err)

	languages[0] = "java"
	project.Languages()[0] = "rust"

	assert.Equal(t, []string{"go"}, project.Languages())
}

func TestGateRulesCarryWhatTheirKindDeclares(t *testing.T) {
	maxError, minResolved := 1, 3
	minDelta := -1.5
	eighty, seventy, four := 80.0, 70.0, 4

	findings := declaredproject.FindingsRule(&maxError, nil, nil, &minResolved)
	coverage := declaredproject.CoverageRule(&eighty, &minDelta)
	newCode := declaredproject.NewCodeCoverageRule(&seventy)
	violations := declaredproject.ViolationsRule(&four, &minResolved)
	license := declaredproject.LicenseRule([]string{"GPL-3.0"})

	assert.Equal(t, declaredproject.KindFindings, findings.Kind())
	require.NotNil(t, findings.MaxError())
	assert.Equal(t, 1, *findings.MaxError())
	assert.Nil(t, findings.MaxWarning())
	assert.Nil(t, findings.MaxNote())
	require.NotNil(t, findings.MinResolved())
	assert.Equal(t, 3, *findings.MinResolved())
	assert.Equal(t, declaredproject.KindCoverage, coverage.Kind())
	require.NotNil(t, coverage.Min())
	assert.InDelta(t, 80.0, *coverage.Min(), 0)
	require.NotNil(t, coverage.MinDelta())
	assert.InDelta(t, -1.5, *coverage.MinDelta(), 0)
	assert.Equal(t, declaredproject.KindNewCodeCoverage, newCode.Kind())
	require.NotNil(t, newCode.Min())
	assert.InDelta(t, 70.0, *newCode.Min(), 0)
	assert.Equal(t, declaredproject.KindArchitectureViolations, violations.Kind())
	require.NotNil(t, violations.Max())
	assert.Equal(t, 4, *violations.Max())
	assert.Equal(t, declaredproject.KindLicense, license.Kind())
	assert.Equal(t, []string{"GPL-3.0"}, license.Forbidden())
}

func TestProjectsKeepTheOrderOfTheDeclaration(t *testing.T) {
	declared, err := declaredproject.Projects{}.Add(declare(t, "core", "//core/..."))
	require.NoError(t, err)
	declared, err = declared.Add(declare(t, "cli", "//cli/..."))
	require.NoError(t, err)

	names := make([]string, 0, len(declared.List()))
	for _, project := range declared.List() {
		names = append(names, project.Name())
	}
	assert.Equal(t, []string{"core", "cli"}, names)
}

func TestProjectsRefuseTwoProjectsWithOneKey(t *testing.T) {
	declared, err := declaredproject.Projects{}.Add(declare(t, "Web App", "//web/..."))
	require.NoError(t, err)

	_, err = declared.Add(declare(t, "web-app", "//other/..."))

	require.Error(t, err)
	assert.Equal(t, `gives the key "web-app" already given by projects[0] "Web App"`, err.Error())
}

func TestProjectsRefuseTwoProjectsWithOnePattern(t *testing.T) {
	declared, err := declaredproject.Projects{}.Add(declare(t, "web", "//web/..."))
	require.NoError(t, err)

	_, err = declared.Add(declare(t, "api", "//web/..."))

	require.ErrorIs(t, err, declaredproject.ErrDuplicateTargetPattern)
	assert.Equal(t, "duplicate target pattern: //web/...", err.Error())
}

func TestProjectsLeaveTheNamesWithoutAKeyToTheProjectRules(t *testing.T) {
	declared, err := declaredproject.Projects{}.Add(declare(t, "!!!", "//a/..."))
	require.NoError(t, err)

	declared, err = declared.Add(declare(t, "???", "//b/..."))

	require.NoError(t, err)
	assert.Len(t, declared.List(), 2)
}

func TestAddLeavesTheProjectsItWasCalledOnAsTheyWere(t *testing.T) {
	declared, err := declaredproject.Projects{}.Add(declare(t, "core", "//core/..."))
	require.NoError(t, err)

	_, err = declared.Add(declare(t, "cli", "//cli/..."))
	require.NoError(t, err)

	assert.Len(t, declared.List(), 1)
}

func TestProjectsListIsACopy(t *testing.T) {
	declared, err := declaredproject.Projects{}.Add(declare(t, "core", "//core/..."))
	require.NoError(t, err)

	declared.List()[0] = declare(t, "other", "//other/...")

	assert.Equal(t, "core", declared.List()[0].Name())
}

func TestAGateThatWasWrittenCannotBeEmpty(t *testing.T) {
	_, err := declaredproject.New("web", projecttest.TargetPattern(t, "//web/..."), nil, nil, planOf(t, "//web/..."), declaredproject.GateWritten())

	require.Error(t, err)
	var empty declaredproject.EmptyGateError
	require.ErrorAs(t, err, &empty)
	assert.Equal(t, "quality_gate: has no rules: list the rules of the gate or remove quality_gate", err.Error())
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestAGateThatWasWrittenWithRulesIsKept(t *testing.T) {
	zero := 0

	project, err := declaredproject.New("web", projecttest.TargetPattern(t, "//web/..."), nil, []declaredproject.GateRule{declaredproject.FindingsRule(&zero, nil, nil, nil)}, planOf(t, "//web/..."), declaredproject.GateWritten())

	require.NoError(t, err)
	assert.Len(t, project.Gate(), 1)
}

func TestAProjectThatWritesNoGateHasNone(t *testing.T) {
	assert.Empty(t, declare(t, "web", "//web/...").Gate())
}

func TestAFindingsRuleThatWritesSomeSeveritiesAllowsNoneOfTheOthers(t *testing.T) {
	two := 2

	limits, counted := declaredproject.FindingsRule(nil, &two, nil, nil).SeverityLimits()

	assert.True(t, counted)
	assert.Equal(t, 0, limits.MaxError())
	assert.Equal(t, 2, limits.MaxWarning())
	assert.Equal(t, 0, limits.MaxNote())
}

func TestAFindingsRuleThatWritesNoSeverityIsZeroTolerance(t *testing.T) {
	_, counted := declaredproject.FindingsRule(nil, nil, nil, nil).SeverityLimits()

	assert.False(t, counted)
}

func TestNewRefusesAProjectNameThatIsNotARelativePathOfPlainParts(t *testing.T) {
	for _, name := range []string{"../../x", "/abs", "./team", "team//app", "a/../b", "team/", "..", ".", "a/./b", "team/..", "/", "//", "../x", "x/..", "a/ /b", "a/.. /b", "a/ ../b"} {
		_, err := declaredproject.New(name, projecttest.TargetPattern(t, "//x/..."), nil, nil, planOf(t, "//x/..."))

		require.ErrorIs(t, err, declaredproject.ErrInvalidDeclaration, name)
		assert.Contains(t, err.Error(), fmt.Sprintf("project %q", name), name)
		assert.Contains(t, err.Error(), `as in "team/app"`, name)
	}
}

func TestNewAcceptsAProjectNameThatIsARelativePathOfPlainParts(t *testing.T) {
	for _, name := range []string{"web", "team/app", "team/sub/app", "Web App", "a.b", "a/.b", "a/b..c", "..a", "a..", ".hidden/x", "my_service/v2"} {
		project, err := declaredproject.New(name, projecttest.TargetPattern(t, "//x/..."), nil, nil, planOf(t, "//x/..."))

		require.NoError(t, err, name)
		assert.Equal(t, name, project.Name())
	}
}

func TestNewLeavesABlankNameToTheCheckOfTheKey(t *testing.T) {
	project, err := declaredproject.New("   ", projecttest.TargetPattern(t, "//x/..."), nil, nil, planOf(t, "//x/..."))

	require.NoError(t, err)
	assert.Equal(t, "   ", project.Name())
}
