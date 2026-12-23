package finalize_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

func gateOf(t *testing.T, rules ...gatepolicy.Rule) gatepolicy.Policy {
	t.Helper()
	policy, err := gatepolicy.NewPolicy(rules)
	require.NoError(t, err)
	return policy
}

func ruleOf(t *testing.T, subtype, strategy string, opts ...gatepolicy.RuleOption) gatepolicy.Rule {
	t.Helper()
	rule, err := gatepolicy.NewRule(subtype, strategy, opts...)
	require.NoError(t, err)
	return rule
}

func minResolvedGate(t *testing.T, minimum int) gatepolicy.Policy {
	t.Helper()
	return gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(minimum)))
}

func maxViolationsGate(t *testing.T, maximum float64, opts ...gatepolicy.RuleOption) gatepolicy.Policy {
	t.Helper()
	all := append([]gatepolicy.RuleOption{gatepolicy.WithThreshold(gatepolicy.ThresholdMax, maximum)}, opts...)
	return gateOf(t, ruleOf(t, "architecture", gatepolicy.StrategyMaxViolations, all...))
}

func projectWithGate(t *testing.T, env *environment, gate gatepolicy.Policy) projectagg.Project {
	t.Helper()
	project := mustProject(t, "test", "test", "//test/...")
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)
	return project
}

func finalizeCaseFile(t *testing.T, env *environment, caseF casefileagg.CaseFile, opts ...finalize.Option) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	return executeOnRepo(t, cfRepo, env, caseF, opts...)
}

func executeOnRepo(t *testing.T, cfRepo *fakeCaseFileRepo, env *environment, caseF casefileagg.CaseFile, opts ...finalize.Option) finalize.Result {
	t.Helper()
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), opts...)
	require.NoError(t, err)
	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecuteJudgesMinResolvedWithTheBaselineOfTheDefaultBranchNotTheOwn(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, minResolvedGate(t, 1))
	env.baseline(t, project, "main", []string{"fp-1", "fp-2"}, nil, nil, nil)
	env.baseline(t, project, "feature", []string{"fp-1"}, nil, nil, nil)
	caseF := mustCaseFileWithFindings(t, project.ID(), "feature", []string{"fp-1"})

	result := finalizeCaseFile(t, env, caseF)

	assert.Equal(t, "pass", result.Verdict.Outcome, "fp-2 is resolved against the default branch")
}

func TestExecuteJudgesTheSecondRunOfABranchLikeTheFirst(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, minResolvedGate(t, 1))
	env.baseline(t, project, "main", []string{"fp-1", "fp-2"}, nil, nil, nil)
	cfRepo := newFakeCaseFileRepo()
	first := mustCaseFileWithFindings(t, project.ID(), "feature", []string{"fp-1"})
	second := mustCaseFileWithFindings(t, project.ID(), "feature", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), first))
	require.NoError(t, cfRepo.Save(context.Background(), second))

	firstResult := executeOnRepo(t, cfRepo, env, first)
	secondResult := executeOnRepo(t, cfRepo, env, second)

	assert.Equal(t, "pass", firstResult.Verdict.Outcome)
	assert.Equal(t, "pass", secondResult.Verdict.Outcome)
	assert.Equal(t, firstResult.Verdict.Rulings, secondResult.Verdict.Rulings)
}

func TestExecuteJudgesTheDeltaTheSameOnTheDefaultBranchAndOnABranchWithoutItsOwnBaseline(t *testing.T) {
	for _, gate := range []gatepolicy.Policy{minResolvedGate(t, 1), minResolvedGate(t, 2)} {
		onMain := newEnvironment()
		mainProject := projectWithGate(t, onMain, gate)
		onMain.baseline(t, mainProject, "main", []string{"fp-1", "fp-2"}, nil, nil, nil)
		onBranch := newEnvironment()
		branchProject := projectWithGate(t, onBranch, gate)
		onBranch.baseline(t, branchProject, "main", []string{"fp-1", "fp-2"}, nil, nil, nil)

		main := finalizeCaseFile(t, onMain, mustCaseFileWithFindings(t, mainProject.ID(), "main", []string{"fp-1"}))
		branch := finalizeCaseFile(t, onBranch, mustCaseFileWithFindings(t, branchProject.ID(), "feature", []string{"fp-1"}))

		assert.Equal(t, main.Verdict.Outcome, branch.Verdict.Outcome)
		assert.Equal(t, main.Verdict.Rulings, branch.Verdict.Rulings)
		assert.Equal(t, main.Delta.FixedCount, branch.Delta.FixedCount)
	}
}

func TestExecuteJudgesAFreshEvaluationAsAbsolute(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(3))))
	env.baseline(t, project, "main", []string{"fp-1"}, nil, nil, nil)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	caseF.MarkFreshEvaluation()

	result := finalizeCaseFile(t, env, caseF)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	for _, ruling := range result.Verdict.Rulings {
		assert.NotContains(t, ruling.Detail, "resolved", "no delta is evaluated")
	}
	assert.False(t, result.Counters.HasTracking)
	assert.False(t, result.BaselineCreated)
	assert.Zero(t, env.saves(), "a fresh evaluation does not write the baseline")
	assert.Equal(t, []string{"fp-1"}, env.loaded(t, project, "main").Standing().Fingerprints())
}

func TestExecuteCountsOnlyTheArchitectureViolationsTheDefaultBranchDoesNotKnow(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, maxViolationsGate(t, 0))
	known := mustViolation(t, "layer", "api", "domain", "forbidden import")
	added := mustViolation(t, "layer", "web", "domain", "forbidden import")
	env.baseline(t, project, "main", nil, []string{known.ID()}, nil, nil)
	caseF := caseFileWithArchitectureEvidence(t, project, known, added)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	assert.Contains(t, ruling(t, result, "architecture").Detail, "1 violations (max 0)")
	assert.Equal(t, 1, result.Delta.NewViolationsCount)
	assert.Equal(t, 1, result.Delta.ExistingViolationsCount)
}

func TestExecutePassesWhenEveryArchitectureViolationIsAlreadyInTheDefaultBranch(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, maxViolationsGate(t, 0))
	known := mustViolation(t, "layer", "api", "domain", "forbidden import")
	env.baseline(t, project, "main", nil, []string{known.ID()}, nil, nil)
	caseF := caseFileWithArchitectureEvidence(t, project, known)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func TestExecuteCountsResolvedArchitectureViolationsForMinResolved(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, maxViolationsGate(t, 5, gatepolicy.WithMinResolved(1)))
	kept := mustViolation(t, "layer", "api", "domain", "forbidden import")
	gone := mustViolation(t, "layer", "web", "domain", "forbidden import")
	env.baseline(t, project, "main", nil, []string{kept.ID(), gone.ID()}, nil, nil)
	caseF := caseFileWithArchitectureEvidence(t, project, kept)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Equal(t, 1, result.Delta.FixedViolationsCount)
}

func TestExecuteFilteringArchitectureEvidenceThatIsAlreadyNewChangesNothing(t *testing.T) {
	known := mustViolation(t, "layer", "api", "domain", "forbidden import")
	added := mustViolation(t, "layer", "web", "domain", "forbidden import")
	run := func(violations ...architecture.Violation) finalize.Result {
		env := newEnvironment()
		project := projectWithGate(t, env, maxViolationsGate(t, 0))
		env.baseline(t, project, "main", nil, []string{known.ID()}, nil, nil)
		return executeFinalizeOutcome(t, env, project, caseFileWithArchitectureEvidence(t, project, violations...), finalize.WithArchIDs([]string{known.ID(), added.ID()}))
	}

	everything := run(known, added)
	alreadyFiltered := run(added)

	assert.Equal(t, everything.Verdict.Rulings, alreadyFiltered.Verdict.Rulings)
	assert.Equal(t, everything.Delta.NewViolationsCount, alreadyFiltered.Delta.NewViolationsCount)
	assert.Equal(t, everything.Delta.FixedViolationsCount, alreadyFiltered.Delta.FixedViolationsCount)
}

func TestExecuteJudgesEveryArchitectureViolationOfAFreshEvaluation(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, maxViolationsGate(t, 0))
	known := mustViolation(t, "layer", "api", "domain", "forbidden import")
	env.baseline(t, project, "main", nil, []string{known.ID()}, nil, nil)
	caseF := caseFileWithArchitectureEvidence(t, project, known)
	caseF.MarkFreshEvaluation()

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "fail", result.Verdict.Outcome)
}

func ruling(t *testing.T, result finalize.Result, subtype string) finalize.RulingView {
	t.Helper()
	for _, candidate := range result.Verdict.Rulings {
		if candidate.Subtype == subtype {
			return candidate
		}
	}
	require.Failf(t, "ruling missing", "no %s ruling in %v", subtype, result.Verdict.Rulings)
	return finalize.RulingView{}
}

func TestExecuteFailsALicenseRuleWithoutLicenseEvidenceWhenSubmittedEvidenceIsRequired(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, gateOf(t, ruleOf(t, "license", gatepolicy.StrategyForbiddenList, gatepolicy.WithForbidden([]string{"GPL-3.0"}))))
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)

	required := finalizeCaseFile(t, env, caseF, finalize.WithSubmittedEvidenceRequired())
	lenient := finalizeCaseFile(t, env, mustCaseFileWithFindings(t, project.ID(), "main", nil))

	assert.Equal(t, "fail", required.Verdict.Outcome)
	assert.Equal(t, "no license evidence was submitted", ruling(t, required, "license").Detail)
	assert.Equal(t, "pass", lenient.Verdict.Outcome, "locally a license rule without evidence keeps passing")
}

func TestExecuteFailsACoverageRuleWithoutCoverageEvidenceWhenSubmittedEvidenceIsRequired(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, coverageGate(t))
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)

	result := finalizeCaseFile(t, env, caseF, finalize.WithSubmittedEvidenceRequired())

	assert.Equal(t, "fail", result.Verdict.Outcome)
	assert.Equal(t, "no coverage evidence was submitted", ruling(t, result, "coverage").Detail)
}

func TestNewCommandMapsWhatTheClientReportedOntoTheJudgement(t *testing.T) {
	tests := []struct {
		name     string
		reported finalize.Reported
	}{
		{name: "tests passed", reported: finalize.Reported{Tests: "passed"}},
		{name: "tests failed with no coverage because they failed", reported: finalize.Reported{Tests: "failed", CoverageGap: "tests_failed"}},
		{name: "tests incomplete", reported: finalize.Reported{Tests: "incomplete"}},
		{name: "tests not run with no tests found", reported: finalize.Reported{Tests: "not_run", CoverageGap: "no_tests"}},
		{name: "no coverage data and new code undetermined", reported: finalize.Reported{Tests: "passed", CoverageGap: "no_data", NewCodeGap: true}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := finalize.NewCommand(testTenant.String(), "cf-1", finalize.WithReported(tcase.reported))

			require.NoError(t, err)
		})
	}
}

func TestNewCommandRejectsWhatTheClientReportedThatItDoesNotKnow(t *testing.T) {
	for _, reported := range []finalize.Reported{
		{Tests: ""},
		{Tests: "green"},
		{Tests: "passed", CoverageGap: "sunspots"},
	} {
		_, err := finalize.NewCommand(testTenant.String(), "cf-1", finalize.WithReported(reported))

		require.ErrorIs(t, err, finalize.ErrInvalidCommand, "%+v", reported)
	}
}

func TestExecuteJudgesWhatTheClientReported(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, coverageGate(t))
	cases := map[string]struct {
		reported finalize.Reported
		subtype  string
		detail   string
	}{
		"tests failed":        {finalize.Reported{Tests: "failed"}, "tests", "tests failed"},
		"tests incomplete":    {finalize.Reported{Tests: "incomplete"}, "tests", "tests could not be fully run (the Bazel run did not complete)"},
		"coverage unmeasured": {finalize.Reported{Tests: "passed", CoverageGap: "no_tests"}, "coverage", "coverage was not measured: no tests found"},
	}
	for name, tcase := range cases {
		t.Run(name, func(t *testing.T) {
			caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)

			result := finalizeCaseFile(t, env, caseF, finalize.WithReported(tcase.reported), finalize.WithSubmittedEvidenceRequired())

			assert.Equal(t, "fail", result.Verdict.Outcome)
			assert.Equal(t, tcase.detail, ruling(t, result, tcase.subtype).Detail)
		})
	}
}

func TestExecuteAddsNoTestsRulingWhenTheClientRanNoTests(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, gateOf(t))
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)

	result := finalizeCaseFile(t, env, caseF, finalize.WithReported(finalize.Reported{Tests: "not_run"}))

	for _, candidate := range result.Verdict.Rulings {
		assert.NotEqual(t, "tests", candidate.Subtype)
	}
}

func TestExecuteCountsTheViolationsOfEveryArchitectureEvidence(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, maxViolationsGate(t, 0))
	known := mustViolation(t, "layer", "api", "domain", "forbidden import")
	added := mustViolation(t, "layer", "web", "domain", "forbidden import")
	env.baseline(t, project, "main", nil, []string{known.ID()}, nil, nil)
	caseF := caseFileWithArchitectureEvidence(t, project, known)
	addArchitectureEvidence(t, &caseF, known, added)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	assert.Equal(t, 1, result.Delta.NewViolationsCount)
	assert.Equal(t, 1, result.Delta.ExistingViolationsCount)
}

func TestExecuteEvaluatesArchitectureWhenOnlyTheSecondEvidenceHasViolations(t *testing.T) {
	env := newEnvironment()
	project := projectWithGate(t, env, maxViolationsGate(t, 0))
	added := mustViolation(t, "layer", "web", "domain", "forbidden import")
	caseF := caseFileWithArchitectureEvidence(t, project)
	addArchitectureEvidence(t, &caseF, added)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	assert.Equal(t, 1, result.Delta.NewViolationsCount)
}

func addArchitectureEvidence(t *testing.T, caseF *casefileagg.CaseFile, violations ...architecture.Violation) {
	t.Helper()
	now := time.Now().UTC()
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	archEv, err := evidence.NewEvidence(evidence.SubtypeArchitecture, "archtest", content, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
}
