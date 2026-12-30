package qualitygate_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/dossier"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func gateOf(t *testing.T, rules ...qualitygate.Rule) qualitygate.Gate {
	t.Helper()
	gate, err := qualitygate.NewGate(rules)
	require.NoError(t, err)
	return gate
}

func ruleOf(t *testing.T, subtype evidence.Subtype, strategy qualitygate.Strategy, opts ...qualitygate.RuleOption) qualitygate.Rule {
	t.Helper()
	rule, err := qualitygate.NewRule(subtype, strategy, opts...)
	require.NoError(t, err)
	return rule
}

func dossierOf(t *testing.T, held ...evidence.Content) dossier.Dossier {
	t.Helper()
	source, err := evidence.NewSource("tool")
	require.NoError(t, err)
	submissions := make([]dossier.Submission, 0, len(held))
	for _, content := range held {
		submissions = append(submissions, dossier.Submitted(source, content))
	}
	made, err := dossier.Of(submissions)
	require.NoError(t, err)
	return made
}

func evidenceOf(t *testing.T, subtype evidence.Subtype, content evidence.Content) evidence.Content {
	t.Helper()
	require.Equal(t, subtype, content.Subtype())
	return content
}

func codeQualityEvidence(t *testing.T, count int) evidence.Content {
	t.Helper()
	return evidenceOf(t, evidence.SubtypeCodeQuality, buildFindingsContent(t, buildFindings(t, count, finding.SeverityWarning)))
}

func coverageOf(t *testing.T, total, covered int) evidence.Content {
	t.Helper()
	content, err := coverage.NewContent(total, covered, nil)
	require.NoError(t, err)
	return evidenceOf(t, evidence.SubtypeCoverage, content)
}

func rulingFor(t *testing.T, rulings []verdict.Ruling, subtype evidence.Subtype) verdict.Ruling {
	t.Helper()
	for _, ruling := range rulings {
		if ruling.Subtype() == subtype {
			return ruling
		}
	}
	require.Failf(t, "no ruling", "no ruling for %s", subtype)
	return verdict.Ruling{}
}

func TestEvaluateRulesEachRuleOverTheEvidenceOfItsSubtype(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()))

	failing := gate.Evaluate(dossierOf(t, codeQualityEvidence(t, 2)), nil, circumstances.New())
	passing := gate.Evaluate(dossierOf(t, codeQualityEvidence(t, 0)), nil, circumstances.New())

	assert.False(t, rulingFor(t, failing, evidence.SubtypeCodeQuality).Passed())
	assert.True(t, rulingFor(t, passing, evidence.SubtypeCodeQuality).Passed())
}

func TestEvaluateFailsARuleWhoseEvidenceWasNotSubmitted(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()))

	rulings := gate.Evaluate(dossierOf(t), nil, circumstances.New())

	ruling := rulingFor(t, rulings, evidence.SubtypeCodeQuality)
	assert.False(t, ruling.Passed())
	assert.Equal(t, "no code_quality evidence was submitted", ruling.Detail())
	assert.True(t, ruling.Evaluated())
}

func TestEvaluateLeavesACoverageRuleWithoutEvidenceUnjudgedWhenTheRunHadNoTests(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(50)
	require.NoError(t, err)
	minNew, err := qualitygate.NewMinNewCodeCoverage(50)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent), ruleOf(t, evidence.SubtypeNewCodeCoverage, minNew))

	rulings := gate.Evaluate(dossierOf(t), nil, circumstances.New().WithoutTests())

	assert.False(t, rulingFor(t, rulings, evidence.SubtypeCoverage).Evaluated())
	assert.False(t, rulingFor(t, rulings, evidence.SubtypeNewCodeCoverage).Evaluated())
}

func TestEvaluateFailsARuleThatDoesNotNeedTheTestsWhenItsEvidenceWasNotSubmittedInARunWithoutTests(t *testing.T) {
	maxViolations, err := qualitygate.NewMaxViolations(0)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()), ruleOf(t, evidence.SubtypeArchitecture, maxViolations))

	rulings := gate.Evaluate(dossierOf(t), nil, circumstances.New().WithoutTests())

	for _, subtype := range []evidence.Subtype{evidence.SubtypeCodeQuality, evidence.SubtypeArchitecture} {
		ruling := rulingFor(t, rulings, subtype)
		assert.True(t, ruling.Evaluated(), subtype.String())
		assert.False(t, ruling.Passed(), subtype.String())
		assert.Equal(t, "no "+subtype.String()+" evidence was submitted", ruling.Detail())
	}
}

func TestEvaluateLeavesAnyRuleWithoutEvidenceUnjudgedOverPartOfTheProject(t *testing.T) {
	maxViolations, err := qualitygate.NewMaxViolations(0)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()), ruleOf(t, evidence.SubtypeArchitecture, maxViolations))

	rulings := gate.Evaluate(dossierOf(t), nil, circumstances.New().OverPartOfTheProject())

	assert.False(t, rulingFor(t, rulings, evidence.SubtypeCodeQuality).Evaluated())
	assert.False(t, rulingFor(t, rulings, evidence.SubtypeArchitecture).Evaluated())
}

func TestEvaluateFailsCoverageRulesWhenCoverageCouldNotBeMeasured(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(50)
	require.NoError(t, err)
	minNew, err := qualitygate.NewMinNewCodeCoverage(50)
	require.NoError(t, err)
	gate := gateOf(t,
		ruleOf(t, evidence.SubtypeCoverage, minPercent),
		ruleOf(t, evidence.SubtypeNewCodeCoverage, minNew),
	)
	circumstance := circumstances.New().WithoutCoverage(casefilevo.CoverageNoData)

	rulings := gate.Evaluate(dossierOf(t, coverageOf(t, 10, 10)), nil, circumstance)

	for _, subtype := range []evidence.Subtype{evidence.SubtypeCoverage, evidence.SubtypeNewCodeCoverage} {
		ruling := rulingFor(t, rulings, subtype)
		assert.False(t, ruling.Passed(), subtype.String())
		assert.Equal(t, "coverage was not measured: "+string(casefilevo.CoverageNoData), ruling.Detail())
	}
}

func TestEvaluateFailsACoverageRuleWhoseEvidenceMeasuredNoLine(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(0)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent))

	rulings := gate.Evaluate(dossierOf(t, coverageOf(t, 0, 0)), nil, circumstances.New())

	ruling := rulingFor(t, rulings, evidence.SubtypeCoverage)
	assert.False(t, ruling.Passed())
	assert.Equal(t, "coverage was not measured: "+string(casefilevo.CoverageNoData), ruling.Detail())
}

func TestEvaluateFailsOnlyTheNewCodeRuleWhenOnlyThatCoverageCouldNotBeMeasured(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(50)
	require.NoError(t, err)
	minNew, err := qualitygate.NewMinNewCodeCoverage(50)
	require.NoError(t, err)
	gate := gateOf(t,
		ruleOf(t, evidence.SubtypeCoverage, minPercent),
		ruleOf(t, evidence.SubtypeNewCodeCoverage, minNew),
	)
	circumstance := circumstances.New().WithoutNewCodeCoverage(casefilevo.CoverageNoData)

	rulings := gate.Evaluate(dossierOf(t, coverageOf(t, 10, 10)), nil, circumstance)

	assert.True(t, rulingFor(t, rulings, evidence.SubtypeCoverage).Passed())
	assert.False(t, rulingFor(t, rulings, evidence.SubtypeNewCodeCoverage).Passed())
}

func TestEvaluateAddsTheConditionsOfTheComparison(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(10)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent, qualitygate.WithMinDelta(0)))
	observed := dossierOf(t, coverageOf(t, 10, 5))
	current, err := observed.Standing()
	require.NoError(t, err)
	reference, err := standing.NewCoverage(80, nil)
	require.NoError(t, err)
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), reference)
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	ruling := rulingFor(t, rulings, evidence.SubtypeCoverage)
	assert.False(t, ruling.Passed())
	assert.Contains(t, ruling.Detail(), "coverage delta -30.0% (min 0.0%)")
	names := make([]string, 0, len(ruling.Conditions()))
	for _, condition := range ruling.Conditions() {
		names = append(names, condition.Name())
	}
	assert.Equal(t, []string{"coverage", "coverage change"}, names)
}

func TestEvaluateLeavesTheCoverageChangeIncompleteWhenTheBaselineHasNoCoverage(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(10)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent, qualitygate.WithMinDelta(0)))
	observed := dossierOf(t, coverageOf(t, 10, 5))
	current, err := observed.Standing()
	require.NoError(t, err)
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	ruling := rulingFor(t, rulings, evidence.SubtypeCoverage)
	assert.True(t, ruling.Passed())
	assert.Equal(t, verdict.StateIncomplete, ruling.State())
	assert.Contains(t, ruling.Detail(), "coverage change not compared: the baseline has no coverage")
}

func TestEvaluateFailsARuleWhoseCoverageFellShortEvenWhenTheChangeCouldNotBeCompared(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(80)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent, qualitygate.WithMinDelta(0)))
	observed := dossierOf(t, coverageOf(t, 10, 5))
	current, err := observed.Standing()
	require.NoError(t, err)
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	assert.Equal(t, verdict.StateFailed, rulingFor(t, rulings, evidence.SubtypeCoverage).State())
}

func TestEvaluateJudgesNoCoverageChangeWhenThereIsNothingToCompareWith(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(10)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent, qualitygate.WithMinDelta(0)))

	rulings := gate.Evaluate(dossierOf(t, coverageOf(t, 10, 5)), nil, circumstances.New())

	assert.Equal(t, verdict.StatePassed, rulingFor(t, rulings, evidence.SubtypeCoverage).State())
}

func TestEvaluateAlwaysRulesOnToolExecution(t *testing.T) {
	gate := gateOf(t)
	hard, err := toolexecution.NewFailure("pmd", "crashed")
	require.NoError(t, err)
	soft, err := toolexecution.NewDegradedFailure("semgrep", "partial")
	require.NoError(t, err)
	failed, err := toolexecution.NewContent([]toolexecution.Failure{hard})
	require.NoError(t, err)
	degraded, err := toolexecution.NewContent([]toolexecution.Failure{soft})
	require.NoError(t, err)

	clean := rulingFor(t, gate.Evaluate(dossierOf(t), nil, circumstances.New()), evidence.SubtypeToolExecution)
	hardRuling := rulingFor(t, gate.Evaluate(dossierOf(t, evidenceOf(t, evidence.SubtypeToolExecution, failed)), nil, circumstances.New()), evidence.SubtypeToolExecution)
	softRuling := rulingFor(t, gate.Evaluate(dossierOf(t, evidenceOf(t, evidence.SubtypeToolExecution, degraded)), nil, circumstances.New()), evidence.SubtypeToolExecution)

	assert.True(t, clean.Passed())
	assert.False(t, hardRuling.Passed())
	assert.Equal(t, "pmd: crashed", hardRuling.Detail())
	assert.False(t, softRuling.Passed())
	assert.Equal(t, "semgrep: partial", softRuling.Detail())
	assert.Equal(t, "passed", clean.State().String())
	assert.Equal(t, "failed", hardRuling.State().String())
	assert.Equal(t, "failed", softRuling.State().String())
}

func TestEvaluateFailsOnToolExecutionWhateverKindOfFailureAndNamesEachTool(t *testing.T) {
	gate := gateOf(t)
	hard, err := toolexecution.NewFailure("pmd", "crashed")
	require.NoError(t, err)
	soft, err := toolexecution.NewDegradedFailure("semgrep", "partial")
	require.NoError(t, err)
	nothing, err := toolexecution.NewDegradedFailure("ruff", "analysed nothing in this project")
	require.NoError(t, err)

	for name, failures := range map[string][]toolexecution.Failure{
		"only degraded":     {soft, nothing},
		"hard and degraded": {hard, soft},
		"one degraded":      {nothing},
		"a mix of three":    {soft, hard, nothing},
	} {
		content, err := toolexecution.NewContent(failures)
		require.NoError(t, err)

		ruling := rulingFor(t, gate.Evaluate(dossierOf(t, evidenceOf(t, evidence.SubtypeToolExecution, content)), nil, circumstances.New()), evidence.SubtypeToolExecution)

		assert.False(t, ruling.Passed(), name)
		assert.Equal(t, verdict.StateFailed, ruling.State(), name)
		for _, failed := range failures {
			assert.Contains(t, ruling.Detail(), failed.Tool()+": "+failed.Reason(), name)
		}
	}
}

func TestEvaluateRulesOnTheTestsOnlyWhenTheirResultIsKnown(t *testing.T) {
	gate := gateOf(t)

	for _, known := range []struct {
		result casefilevo.TestResult
		passed bool
	}{{casefilevo.TestsPassed, true}, {casefilevo.TestsFailed, false}, {casefilevo.TestsIncomplete, false}} {
		rulings := gate.Evaluate(dossierOf(t), nil, circumstances.New().WithTests(known.result))
		assert.Equal(t, known.passed, rulingFor(t, rulings, evidence.SubtypeTests).Passed())
	}

	for _, ruling := range gate.Evaluate(dossierOf(t), nil, circumstances.New()) {
		assert.NotEqual(t, evidence.SubtypeTests, ruling.Subtype())
	}
}

func TestEvaluateNamesTheTestsThatFailedInTheRulingOfTheTests(t *testing.T) {
	gate := gateOf(t)
	failed := []string{"//a:one_test", "//a:two_test", "//a:three_test", "//a:four_test"}

	rulings := gate.Evaluate(dossierOf(t), nil, circumstances.New().WithTests(casefilevo.TestsFailed).WithFailedTests(failed))

	assert.Equal(t, "tests failed: //a:one_test, //a:two_test, //a:three_test and 1 more", rulingFor(t, rulings, evidence.SubtypeTests).Detail())
	plain := gate.Evaluate(dossierOf(t), nil, circumstances.New().WithTests(casefilevo.TestsFailed))
	assert.Equal(t, "tests failed", rulingFor(t, plain, evidence.SubtypeTests).Detail())
}

func TestEvaluateKeepsTheOrderOfTheRulesThenToolExecutionThenTests(t *testing.T) {
	gate := gateOf(t,
		ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()),
		ruleOf(t, evidence.SubtypeSecrets, qualitygate.NewZeroTolerance()),
	)

	rulings := gate.Evaluate(dossierOf(t), nil, circumstances.New().WithTests(casefilevo.TestsPassed))

	subtypes := make([]evidence.Subtype, 0, len(rulings))
	for _, ruling := range rulings {
		subtypes = append(subtypes, ruling.Subtype())
	}
	assert.Equal(t, []evidence.Subtype{evidence.SubtypeCodeQuality, evidence.SubtypeSecrets, evidence.SubtypeToolExecution, evidence.SubtypeTests}, subtypes)
}

func TestEvaluateLeavesMinResolvedIncompleteWhenTheBaselineNeverKnewTheKind(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(1)))
	observed := dossierOf(t, codeQualityEvidence(t, 0))
	current, err := observed.Standing()
	require.NoError(t, err)
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	ruling := rulingFor(t, rulings, evidence.SubtypeCodeQuality)
	assert.True(t, ruling.Passed())
	assert.Equal(t, verdict.StateIncomplete, ruling.State())
	assert.Equal(t, "resolved count not compared: the baseline has no code_quality", ruling.Detail())
	for _, condition := range ruling.Conditions() {
		assert.NotEqual(t, "resolved", condition.Name())
	}
}

func TestEvaluateFailsMinResolvedWhenTheBaselineKnewTheKindAndHeldNothingOfIt(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(1)))
	observed := dossierOf(t, codeQualityEvidence(t, 0))
	current, err := observed.Standing()
	require.NoError(t, err)
	filed, err := standing.KnownFindings(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: nil})
	require.NoError(t, err)
	previous := standing.New(filed, standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	ruling := rulingFor(t, rulings, evidence.SubtypeCodeQuality)
	assert.False(t, ruling.Passed())
	assert.Equal(t, "resolved 0 (min 1)", ruling.Detail())
}

func TestEvaluateKeepsFailedARuleWhoseStrategyFailedEvenWhenTheResolvedCountCouldNotBeCompared(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(1)))
	observed := dossierOf(t, codeQualityEvidence(t, 2))
	current, err := observed.Standing()
	require.NoError(t, err)
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	ruling := rulingFor(t, rulings, evidence.SubtypeCodeQuality)
	assert.False(t, ruling.Passed())
	assert.Equal(t, verdict.StateFailed, ruling.State())
}

func TestEvaluateLeavesMinResolvedOfArchitectureIncompleteWhenTheBaselineNeverKnewTheViolations(t *testing.T) {
	maxViolations, err := qualitygate.NewMaxViolations(0)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeArchitecture, maxViolations, qualitygate.WithMinResolved(1)))
	observed := dossierOf(t, buildArchContent(t, 0))
	current, err := observed.Standing()
	require.NoError(t, err)
	filed, err := standing.KnownFindings(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: nil})
	require.NoError(t, err)
	previous := standing.New(filed, standing.UnknownViolations(), standing.Unmeasured())
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	ruling := rulingFor(t, rulings, evidence.SubtypeArchitecture)
	assert.Equal(t, verdict.StateIncomplete, ruling.State())
	assert.Equal(t, "resolved count not compared: the baseline has no architecture", ruling.Detail())
}

func TestEvaluateNeverReadsAFailedCoverageDeltaAsReached(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(10)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent, qualitygate.WithMinDelta(0)))
	observed := dossierOf(t, coverageOf(t, 10000, 7996))
	current, err := observed.Standing()
	require.NoError(t, err)
	reference, err := standing.NewCoverage(80, nil)
	require.NoError(t, err)
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), reference)
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	assert.Contains(t, rulingFor(t, rulings, evidence.SubtypeCoverage).Detail(), "coverage delta -0.1% (min 0.0%)")
}

func TestEvaluateLeavesTheCoverageChangeIncompleteWhenTheBaselineMeasuredAnotherScope(t *testing.T) {
	minPercent, err := qualitygate.NewMinPercentage(10)
	require.NoError(t, err)
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCoverage, minPercent, qualitygate.WithMinDelta(0)))
	pattern, err := projectvo.NewTargetPattern("//core/...")
	require.NoError(t, err)
	narrow, err := projectvo.NewTargetPattern("//core/casefile/...")
	require.NoError(t, err)
	wide, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)
	small, err := projectvo.NewScope(narrow, nil)
	require.NoError(t, err)
	observed := dossierOf(t, coverageOf(t, 10, 5)).LookingAt(small)
	current, err := observed.Standing()
	require.NoError(t, err)
	measured, err := standing.NewCoverage(90, nil)
	require.NoError(t, err)
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), measured.MeasuredOver(wide))
	compared := comparison.Between(previous, current)

	rulings := gate.Evaluate(observed, &compared, circumstances.New().ComparedWith(previous))

	ruling := rulingFor(t, rulings, evidence.SubtypeCoverage)
	assert.True(t, ruling.Passed())
	assert.Equal(t, verdict.StateIncomplete, ruling.State())
	assert.Contains(t, ruling.Detail(), "coverage change not compared: the baseline measured another scope")
}

func TestEvaluateSaysThatTheTestsWereNotEvaluatedWhenTheRunLeftThemOut(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()))

	rulings := gate.Evaluate(dossierOf(t, codeQualityEvidence(t, 0)), nil, circumstances.New().WithoutTests())

	tests := rulingFor(t, rulings, evidence.SubtypeTests)
	assert.False(t, tests.Evaluated())
	assert.Equal(t, verdict.StateNotEvaluated, tests.State())
	assert.True(t, tests.Passed(), "it does not change the verdict")
	result, err := verdict.Compose(rulings, time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, verdict.OutcomePass, result.Outcome())
	assert.False(t, result.AcceptsWhatWasSeen())
}

func TestEvaluateSaysNothingOfTheTestsInARunThatDoesNotSayThatItLeftThemOut(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()))

	for name, circumstance := range map[string]circumstances.Circumstances{
		"without the field of the tests": circumstances.New(),
		"over part of the project":       circumstances.New().OverPartOfTheProject(),
	} {
		for _, ruling := range gate.Evaluate(dossierOf(t, codeQualityEvidence(t, 0)), nil, circumstance) {
			assert.NotEqual(t, evidence.SubtypeTests, ruling.Subtype(), name)
		}
	}
}

func TestEvaluateKeepsTheOrderWhenTheTestsWereLeftOut(t *testing.T) {
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance()))

	rulings := gate.Evaluate(dossierOf(t, codeQualityEvidence(t, 0)), nil, circumstances.New().WithoutTests())

	subtypes := make([]evidence.Subtype, 0, len(rulings))
	for _, ruling := range rulings {
		subtypes = append(subtypes, ruling.Subtype())
	}
	assert.Equal(t, []evidence.Subtype{evidence.SubtypeCodeQuality, evidence.SubtypeToolExecution, evidence.SubtypeTests}, subtypes)
}
