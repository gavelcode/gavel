package finalize_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func between(t *testing.T, rule, sourcePkg, targetPkg, sourceLayer, targetLayer string) architecture.Violation {
	t.Helper()
	violation, err := architecture.NewViolation(rule, sourcePkg, targetPkg, "forbidden", architecture.BetweenLayers(sourceLayer, targetLayer))
	require.NoError(t, err)
	return violation
}

func projectWithTheOldBaseline(t *testing.T, env *environment, gate gatepolicy.Policy, violationIDs ...string) projectagg.Project {
	t.Helper()
	project := projectWithGate(t, env, gate)
	env.baseline(t, project, "main", []string{"fp-1"}, violationIDs, nil, nil)
	return project
}

func TestExecuteReadsTheViolationsBetweenTheLayersOfAnOldBaselineAsExisting(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 0), "r:ui:infra")
	caseF := caseFileWithArchitectureEvidence(t, project,
		between(t, "r", "ui/a", "infra/x", "ui", "infra"),
		between(t, "r", "ui/b", "infra/y", "ui", "infra"))

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Zero(t, result.Delta.NewViolationsCount)
	assert.Equal(t, 2, result.Delta.ExistingViolationsCount)
	assert.Zero(t, result.Delta.FixedViolationsCount)
	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, env.loaded(t, project, "main").Standing().ViolationIDs())
}

func TestExecuteReportsAViolationInAnotherPackageOfTheLayersOnceTheBaselineHasTheExactNames(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 0), "r:ui:infra")
	first := caseFileWithArchitectureEvidence(t, project,
		between(t, "r", "ui/a", "infra/x", "ui", "infra"),
		between(t, "r", "ui/b", "infra/y", "ui", "infra"))
	executeFinalizeOutcome(t, env, project, first)
	second := caseFileWithArchitectureEvidence(t, project,
		between(t, "r", "ui/a", "infra/x", "ui", "infra"),
		between(t, "r", "ui/b", "infra/y", "ui", "infra"),
		between(t, "r", "ui/c", "infra/z", "ui", "infra"))

	result := executeFinalizeOutcome(t, env, project, second)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	assert.Equal(t, 1, result.Delta.NewViolationsCount)
	assert.Equal(t, 2, result.Delta.ExistingViolationsCount)
	assert.Equal(t, map[string]bool{"r:ui/c->infra/z": true}, result.Delta.NewViolationIDs)
}

func TestExecuteLeavesTheExactNamesInPlaceOfAnOldOneWhenTheRunFailsForAnotherReason(t *testing.T) {
	env := newEnvironment()
	gate := gateOf(t,
		ruleOf(t, "architecture", gatepolicy.StrategyMaxViolations, gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 0)),
		ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance))
	project := projectWithGate(t, env, gate)
	env.baseline(t, project, "main", []string{"fp-old"}, []string{"r:ui:infra"}, nil, nil)
	caseF := caseFileWithArchitectureEvidence(t, project,
		between(t, "r", "ui/a", "infra/x", "ui", "infra"),
		between(t, "r", "ui/b", "infra/y", "ui", "infra"))

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, env.loaded(t, project, "main").Standing().ViolationIDs())
}

func TestExecuteTakesAnOldViolationNameThatNoViolationOfTheRunAnswersToAsResolved(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 0), "r:ui:infra")
	caseF := caseFileWithArchitectureEvidence(t, project)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, 1, result.Delta.FixedViolationsCount)
	assert.Empty(t, env.loaded(t, project, "main").Standing().ViolationIDs())
}

func TestExecuteReportsAViolationInAnotherPackageOfTheSameLayersAgainstAnExactBaseline(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 0), "r:ui/a->infra/x")
	caseF := caseFileWithArchitectureEvidence(t, project,
		between(t, "r", "ui/a", "infra/x", "ui", "infra"),
		between(t, "r", "ui/b", "infra/y", "ui", "infra"))

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, 1, result.Delta.NewViolationsCount)
	assert.Equal(t, "fail", result.Verdict.Outcome)
}

func TestExecuteDoesNotReadPackagesNamedLikeTheirLayersAsTheNameOfTheLayers(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 0), "r:domain->infrastructure")
	caseF := caseFileWithArchitectureEvidence(t, project,
		between(t, "r", "domain/order", "infrastructure/db", "domain", "infrastructure"))

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, 1, result.Delta.NewViolationsCount)
	assert.Equal(t, "fail", result.Verdict.Outcome)
}

func TestExecuteKeepsTheIdentityOfTheViolationsOfAToolThatStatesNoLayers(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 0), "r:a:b")
	caseF := caseFileWithArchitectureEvidence(t, project,
		mustViolation(t, "r", "a", "b", "forbidden"),
		mustViolation(t, "r", "a", "c", "forbidden"))

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, 1, result.Delta.NewViolationsCount)
	assert.Equal(t, 1, result.Delta.ExistingViolationsCount)
	assert.Equal(t, map[string]bool{"r:a:c": true}, result.Delta.NewViolationIDs)
}

func twoFilesBreakingTheSameRule(t *testing.T) []architecture.Violation {
	t.Helper()
	first, err := architecture.NewViolation("r", "ui/a", "infra/x", "a.go imports infra/x", architecture.BetweenLayers("ui", "infra"))
	require.NoError(t, err)
	second, err := architecture.NewViolation("r", "ui/a", "infra/x", "b.go imports infra/x", architecture.BetweenLayers("ui", "infra"))
	require.NoError(t, err)
	return []architecture.Violation{first, second}
}

func TestExecuteSaysTheSameNumberInTheRulingAndInTheDeltaWhenTwoFilesBreakTheSameRule(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 0), "r:other->pkg")
	caseF := caseFileWithArchitectureEvidence(t, project, twoFilesBreakingTheSameRule(t)...)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	assert.Contains(t, ruling(t, result, "architecture").Detail, "1 violations (max 0)")
	assert.Equal(t, 1, result.Delta.NewViolationsCount)
}

func TestExecuteAllowsOneViolationWhenTwoFilesBreakTheSameRule(t *testing.T) {
	env := newEnvironment()
	project := projectWithTheOldBaseline(t, env, maxViolationsGate(t, 1), "r:other->pkg")
	caseF := caseFileWithArchitectureEvidence(t, project, twoFilesBreakingTheSameRule(t)...)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Equal(t, 1, result.Delta.NewViolationsCount)
}
