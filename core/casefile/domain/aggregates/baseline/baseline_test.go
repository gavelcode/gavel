package baseline_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	testProject = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

func branchOf(t *testing.T, name string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func coverageOf(t *testing.T, percent float64) standing.Coverage {
	t.Helper()
	coverage, err := standing.NewCoverage(percent, nil)
	require.NoError(t, err)
	return coverage
}

func snap(fingerprints, violations []string, coverage standing.Coverage) standing.Standing {
	if violations == nil {
		return standing.New(casefiletest.KnownFindings(fingerprints), standing.UnknownViolations(), coverage)
	}
	return standing.New(casefiletest.KnownFindings(fingerprints), standing.KnownViolations(violations), coverage)
}

func seeded(t *testing.T, first standing.Standing) baseline.Baseline {
	t.Helper()
	got, err := baseline.Seed(testTenant, testProject, branchOf(t, "main"), first)
	require.NoError(t, err)
	return got
}

var evaluatedAt = time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)

func outcome(t *testing.T, value string) verdict.Result {
	t.Helper()
	var rulings []verdict.Ruling
	if value == "pass" {
		rulings = []verdict.Ruling{verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""), verdict.NewRuling(evidence.SubtypeArchitecture, true, "")}
	}
	result, err := verdict.ReconstituteResult(value, rulings, evaluatedAt)
	require.NoError(t, err)
	return result
}

func incompleteAnalysis(t *testing.T) verdict.Result {
	t.Helper()
	result, err := verdict.Compose([]verdict.Ruling{verdict.NewRuling(evidence.SubtypeToolExecution, false, "bazel: some targets failed to build")}, evaluatedAt)
	require.NoError(t, err)
	return result
}

func TestSeedStartsAtVersionZeroWithTheFirstStanding(t *testing.T) {
	first := snap([]string{"fp-2", "fp-1"}, []string{"v-1"}, coverageOf(t, 80))

	got, err := baseline.Seed(testTenant, testProject, branchOf(t, "main"), first)

	require.NoError(t, err)
	assert.Equal(t, testTenant, got.TenantID())
	assert.Equal(t, testProject, got.ProjectID())
	assert.Equal(t, "main", got.Branch().String())
	assert.Equal(t, first, got.Standing())
	assert.Equal(t, 0, got.Version())
}

func TestSeedRejectsZeroTenantAndZeroBranch(t *testing.T) {
	_, err := baseline.Seed(tenant.TenantID{}, testProject, branchOf(t, "main"), standing.Standing{})
	require.ErrorIs(t, err, baseline.ErrInvalidBaseline)
	assert.Equal(t, failure.Validation, failure.Of(err))

	_, err = baseline.Seed(testTenant, testProject, casefilevo.Branch{}, standing.Standing{})
	require.ErrorIs(t, err, baseline.ErrInvalidBaseline)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestSeedRejectsZeroProject(t *testing.T) {
	_, err := baseline.Seed(testTenant, projectvo.ProjectID{}, branchOf(t, "main"), standing.Standing{})

	require.ErrorIs(t, err, baseline.ErrInvalidBaseline)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestReconstituteRestoresEveryField(t *testing.T) {
	stored := snap([]string{"fp-1"}, []string{"v-1"}, coverageOf(t, 61.5))

	got, err := baseline.Reconstitute(testTenant, testProject, branchOf(t, "release"), stored, time.Time{}, 7)

	require.NoError(t, err)
	assert.Equal(t, testTenant, got.TenantID())
	assert.Equal(t, testProject, got.ProjectID())
	assert.Equal(t, "release", got.Branch().String())
	assert.Equal(t, stored, got.Standing())
	assert.Equal(t, 7, got.Version())
}

func TestReconstituteRejectsInvalidState(t *testing.T) {
	tests := []struct {
		name    string
		tenant  tenant.TenantID
		branch  casefilevo.Branch
		version int
	}{
		{name: "version zero", tenant: testTenant, branch: branchOf(t, "main"), version: 0},
		{name: "negative version", tenant: testTenant, branch: branchOf(t, "main"), version: -1},
		{name: "zero tenant", tenant: tenant.TenantID{}, branch: branchOf(t, "main"), version: 1},
		{name: "zero branch", tenant: testTenant, branch: casefilevo.Branch{}, version: 1},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := baseline.Reconstitute(testCase.tenant, testProject, testCase.branch, standing.Standing{}, time.Time{}, testCase.version)

			require.ErrorIs(t, err, baseline.ErrInvalidBaseline)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestReconstituteRejectsZeroProject(t *testing.T) {
	_, err := baseline.Reconstitute(testTenant, projectvo.ProjectID{}, branchOf(t, "main"), standing.Standing{}, time.Time{}, 1)

	require.ErrorIs(t, err, baseline.ErrInvalidBaseline)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestApplyVerdictPassReplacesTheStanding(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, []string{"old-v"}, coverageOf(t, 70)))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"new"}, []string{"new-v"}, coverageOf(t, 90)), time.Time{}))

	assert.Equal(t, []string{"new"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"new-v"}, current.Standing().ViolationIDs())
	percent, _ := current.Standing().Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001)
}

func TestApplyVerdictPassKeepsKnownCoverageWhenTheRunCouldNotMeasureIt(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, nil, coverageOf(t, 70)))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"new"}, nil, standing.Unmeasured()), time.Time{}))

	assert.Equal(t, []string{"new"}, current.Standing().Fingerprints())
	percent, measured := current.Standing().Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 70, percent, 0.001)
}

func TestApplyVerdictPassKeepsKnownViolationsWhenTheRunDidNotEvaluateThem(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, []string{"old-v"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"new"}, nil, standing.Unmeasured()), time.Time{}))

	assert.True(t, current.Standing().Violations().IsKnown())
	assert.Equal(t, []string{"old-v"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictPassRecordsAnEvaluatedEmptyListOfViolations(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, []string{"old-v"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"new"}, []string{}, standing.Unmeasured()), time.Time{}))

	assert.True(t, current.Standing().Violations().IsKnown())
	assert.Empty(t, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailKeepsKnownViolationsWhenTheRunDidNotEvaluateThem(t *testing.T) {
	current := seeded(t, snap([]string{"fp"}, []string{"v1"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), snap([]string{"fp"}, nil, standing.Unmeasured()), time.Time{}))

	assert.Equal(t, []string{"v1"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailNeverMakesUnknownViolationsKnown(t *testing.T) {
	current := seeded(t, snap([]string{"fp"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), snap([]string{"fp"}, []string{"v1"}, standing.Unmeasured()), time.Time{}))

	assert.False(t, current.Standing().Violations().IsKnown())
	assert.Empty(t, current.Standing().ViolationIDs())
}

func TestApplyVerdictPassMakesUnknownViolationsKnown(t *testing.T) {
	current := seeded(t, snap([]string{"fp"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"fp"}, []string{"v1"}, standing.Unmeasured()), time.Time{}))

	assert.True(t, current.Standing().Violations().IsKnown())
	assert.Equal(t, []string{"v1"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailOnlyShrinksTheStanding(t *testing.T) {
	current := seeded(t, snap([]string{"fp1", "fp2"}, []string{"v1", "v2"}, coverageOf(t, 70)))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), snap([]string{"fp2", "fp3"}, []string{"v3"}, coverageOf(t, 10)), time.Time{}))

	assert.Equal(t, []string{"fp2"}, current.Standing().Fingerprints())
	assert.Empty(t, current.Standing().ViolationIDs())
	percent, _ := current.Standing().Coverage().Percent()
	assert.InDelta(t, 70, percent, 0.001, "a failing run does not move the coverage")
}

func notEvaluatedPass(t *testing.T) verdict.Result {
	t.Helper()
	result, err := verdict.Compose([]verdict.Ruling{verdict.NotEvaluated(evidence.SubtypeCoverage)}, evaluatedAt)
	require.NoError(t, err)
	require.Equal(t, verdict.OutcomePass, result.Outcome())
	return result
}

func TestApplyVerdictPassOfARuleNobodyEvaluatedAddsNothingNew(t *testing.T) {
	current := seeded(t, snap([]string{"old", "fixed"}, []string{"old-v"}, coverageOf(t, 70)))

	current.ApplyVerdict(offer.Of(notEvaluatedPass(t), snap([]string{"old", "brand-new"}, []string{"old-v", "new-v"}, coverageOf(t, 90)), time.Time{}))

	assert.Equal(t, []string{"old"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"old-v"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictDoesNotChangeTheVersion(t *testing.T) {
	current, err := baseline.Reconstitute(testTenant, testProject, branchOf(t, "main"), snap([]string{"a"}, nil, standing.Unmeasured()), time.Time{}, 4)
	require.NoError(t, err)

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"b"}, nil, standing.Unmeasured()), time.Time{}))

	assert.Equal(t, 4, current.Version())
}

func TestApplyVerdictIncompleteAnalysisLeavesTheStandingUntouched(t *testing.T) {
	first := snap([]string{"fp1", "fp2"}, []string{"v1", "v2"}, coverageOf(t, 70))
	current := seeded(t, first)

	current.ApplyVerdict(offer.Of(incompleteAnalysis(t), snap([]string{"fp2"}, []string{"v1"}, coverageOf(t, 10)), time.Time{}))

	assert.Equal(t, first, current.Standing())
}

func TestApplyVerdictPassKeepsTheFindingsWhenTheRunSubmittedNoFindingEvidence(t *testing.T) {
	current := seeded(t, snap([]string{"a", "b"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), standing.New(standing.UnknownFindings(), standing.UnknownViolations(), coverageOf(t, 90)), time.Time{}))

	assert.Equal(t, []string{"a", "b"}, current.Standing().Fingerprints())
}

func TestApplyVerdictFailKeepsTheFindingsWhenTheRunSubmittedNoFindingEvidence(t *testing.T) {
	current := seeded(t, snap([]string{"a", "b"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), standing.New(standing.UnknownFindings(), standing.UnknownViolations(), coverageOf(t, 90)), time.Time{}))

	assert.Equal(t, []string{"a", "b"}, current.Standing().Fingerprints())
}

func TestApplyVerdictPassRecordsAnObservedEmptyListOfFindings(t *testing.T) {
	current := seeded(t, snap([]string{"a"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), time.Time{}))

	assert.True(t, current.Standing().Findings().IsKnown())
	assert.Empty(t, current.Standing().Fingerprints())
}

func TestApplyVerdictIgnoresARunThatStartedBeforeTheOneTheBaselineStandsFor(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt.Add(time.Hour)))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt))

	assert.Empty(t, current.Standing().Fingerprints())
	assert.Equal(t, evaluatedAt.Add(time.Hour), current.StandsFor())
}

func TestApplyVerdictFailIgnoresARunThatStartedBeforeTheOneTheBaselineStandsFor(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"x", "y"}, nil, standing.Unmeasured()), evaluatedAt.Add(time.Hour)))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt))

	assert.Equal(t, []string{"x", "y"}, current.Standing().Fingerprints())
}

func TestApplyVerdictAppliesARunThatStartedLater(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt.Add(time.Minute)))

	assert.Empty(t, current.Standing().Fingerprints())
	assert.Equal(t, evaluatedAt.Add(time.Minute), current.StandsFor())
}

func TestApplyVerdictAppliesAnyRunToABaselineThatStandsForNoRun(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt))

	assert.Empty(t, current.Standing().Fingerprints())
	assert.Equal(t, evaluatedAt, current.StandsFor())
}

func TestApplyVerdictOfAnIncompleteAnalysisDoesNotMoveTheTimeTheBaselineStandsFor(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt))

	current.ApplyVerdict(offer.Of(incompleteAnalysis(t), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt.Add(time.Hour)))

	assert.Equal(t, evaluatedAt, current.StandsFor())
}

func TestSeedFromRunStandsForThatRun(t *testing.T) {
	got, err := baseline.SeedFromRun(testTenant, testProject, branchOf(t, "main"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt.Add(time.Hour))
	require.NoError(t, err)

	got.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt))

	assert.Equal(t, []string{"x"}, got.Standing().Fingerprints())
}

func TestReconstituteRestoresTheTimeTheBaselineStandsFor(t *testing.T) {
	got, err := baseline.Reconstitute(testTenant, testProject, branchOf(t, "main"), standing.Standing{}, evaluatedAt, 2)

	require.NoError(t, err)
	assert.Equal(t, evaluatedAt, got.StandsFor())
}

func TestApplyVerdictOfAPassingRunTwiceChangesNothing(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"x", "gone"}), standing.KnownViolations([]string{"v"}), coverageOf(t, 80))
	run := standing.New(casefiletest.KnownFindings([]string{"x", "y"}), standing.UnknownViolations(), standing.Unmeasured())
	once := seeded(t, previous)
	once.ApplyVerdict(offer.Of(outcome(t, "pass"), run, evaluatedAt))
	twice := once

	twice.ApplyVerdict(offer.Of(outcome(t, "pass"), run, evaluatedAt))

	assert.Equal(t, once.Standing(), twice.Standing())
	assert.Equal(t, once.StandsFor(), twice.StandsFor())
}

func TestApplyVerdictOfAFailingRunTwiceChangesNothing(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"x", "gone"}), standing.KnownViolations([]string{"v"}), coverageOf(t, 80))
	run := standing.New(casefiletest.KnownFindings([]string{"x", "y"}), standing.KnownViolations([]string{"v", "w"}), coverageOf(t, 70))
	once := seeded(t, previous)
	once.ApplyVerdict(offer.Of(outcome(t, "fail"), run, evaluatedAt))
	twice := once

	twice.ApplyVerdict(offer.Of(outcome(t, "fail"), run, evaluatedAt))

	assert.Equal(t, once.Standing(), twice.Standing())
	assert.Equal(t, once.StandsFor(), twice.StandsFor())
}

func TestApplyVerdictAgainOfARunThatANewerRunSupersededChangesNothing(t *testing.T) {
	older := standing.New(casefiletest.KnownFindings([]string{"old"}), standing.UnknownViolations(), standing.Unmeasured())
	newer := standing.New(casefiletest.KnownFindings([]string{"new"}), standing.UnknownViolations(), standing.Unmeasured())
	current := seeded(t, snap(nil, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), older, evaluatedAt))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), newer, evaluatedAt.Add(time.Hour)))
	moved := current

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), older, evaluatedAt))

	assert.Equal(t, moved.Standing(), current.Standing())
	assert.Equal(t, moved.StandsFor(), current.StandsFor())
}

func seenBetweenLayers(former map[string]string, ids ...string) standing.Standing {
	return standing.New(standing.UnknownFindings(), standing.KnownViolations(ids).FormerlyKnownAs(former), standing.Unmeasured())
}

func TestApplyVerdictPassLeavesTheExactNamesInPlaceOfTheFormerOne(t *testing.T) {
	current := seeded(t, snap(nil, []string{"r:ui:infra"}, standing.Unmeasured()))
	run := seenBetweenLayers(map[string]string{"r:ui/a->infra/x": "r:ui:infra", "r:ui/b->infra/y": "r:ui:infra"}, "r:ui/a->infra/x", "r:ui/b->infra/y")

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), run, evaluatedAt))

	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailLeavesTheExactNamesInPlaceOfTheFormerOne(t *testing.T) {
	current := seeded(t, snap(nil, []string{"r:ui:infra"}, standing.Unmeasured()))
	run := seenBetweenLayers(map[string]string{"r:ui/a->infra/x": "r:ui:infra", "r:ui/b->infra/y": "r:ui:infra"}, "r:ui/a->infra/x", "r:ui/b->infra/y")

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), run, evaluatedAt))

	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailForgetsAFormerNameNoViolationAnswersTo(t *testing.T) {
	current := seeded(t, snap(nil, []string{"r:ui:infra", "r:db:infra"}, standing.Unmeasured()))
	run := seenBetweenLayers(map[string]string{"r:db/a->infra/x": "r:db:infra"}, "r:db/a->infra/x")

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), run, evaluatedAt))

	assert.Equal(t, []string{"r:db/a->infra/x"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictPassWithoutViolationsBetweenTheLayersForgetsTheFormerName(t *testing.T) {
	current := seeded(t, snap(nil, []string{"r:ui:infra"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap(nil, []string{}, standing.Unmeasured()), evaluatedAt))

	assert.Empty(t, current.Standing().ViolationIDs())
	assert.True(t, current.Standing().Violations().IsKnown())
}

func degraded(seen standing.Standing) standing.Standing { return seen.OfAnIncompleteAnalysis() }

func TestApplyVerdictPassOfAnIncompleteAnalysisKeepsWhatItDidNotSee(t *testing.T) {
	current := seeded(t, snap([]string{"old1", "old2"}, []string{"v1", "v2"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), degraded(snap([]string{"old1"}, []string{"v1"}, standing.Unmeasured())), evaluatedAt))

	assert.Equal(t, []string{"old1", "old2"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"v1", "v2"}, current.Standing().ViolationIDs())
	assert.True(t, current.Standing().IsComplete())
}

func TestApplyVerdictPassOfAnIncompleteAnalysisAddsWhatItSawThatWasAccepted(t *testing.T) {
	current := seeded(t, snap([]string{"old1", "old2"}, []string{"v1"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), degraded(snap([]string{"old1", "added"}, []string{"v1", "v-added"}, standing.Unmeasured())), evaluatedAt))

	assert.Equal(t, []string{"added", "old1", "old2"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"v-added", "v1"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailOfAnIncompleteAnalysisRemovesNothing(t *testing.T) {
	current := seeded(t, snap([]string{"old1", "old2"}, []string{"v1", "v2"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), degraded(snap([]string{"old1"}, []string{"v1"}, standing.Unmeasured())), evaluatedAt))

	assert.Equal(t, []string{"old1", "old2"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"v1", "v2"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailOfACompleteAnalysisStillRemovesWhatWasResolved(t *testing.T) {
	current := seeded(t, snap([]string{"old1", "old2"}, []string{"v1", "v2"}, standing.Unmeasured()))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), snap([]string{"old1"}, []string{"v1"}, standing.Unmeasured()), evaluatedAt))

	assert.Equal(t, []string{"old1"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"v1"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailOfAnIncompleteAnalysisKeepsTheFormerName(t *testing.T) {
	current := seeded(t, snap(nil, []string{"r:ui:infra"}, standing.Unmeasured()))
	run := degraded(seenBetweenLayers(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x"))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), run, evaluatedAt))

	assert.Equal(t, []string{"r:ui:infra"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictPassOfAnIncompleteAnalysisKeepsTheFormerNameBesideTheExactOne(t *testing.T) {
	current := seeded(t, snap(nil, []string{"r:ui:infra"}, standing.Unmeasured()))
	run := degraded(seenBetweenLayers(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x"))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), run, evaluatedAt))

	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui:infra"}, current.Standing().ViolationIDs())
}

func TestTheCompleteRunThatFollowsADegradedOneFindsNothingNewUnderAFormerName(t *testing.T) {
	current := seeded(t, snap(nil, []string{"r:ui:infra"}, standing.Unmeasured()))
	former := map[string]string{"r:ui/a->infra/x": "r:ui:infra", "r:ui/b->infra/y": "r:ui:infra"}
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), degraded(seenBetweenLayers(former, "r:ui/a->infra/x")), evaluatedAt))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), seenBetweenLayers(former, "r:ui/a->infra/x", "r:ui/b->infra/y"), evaluatedAt.Add(time.Minute)))

	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, current.Standing().ViolationIDs())
}

func filedUnder(filed map[evidence.Subtype][]string) standing.Standing {
	return standing.New(casefiletest.FindingsOf(filed), standing.UnknownViolations(), standing.Unmeasured())
}

func TestApplyVerdictPassOfARunOfOneSubtypeKeepsWhatTheOthersHad(t *testing.T) {
	current := seeded(t, filedUnder(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), filedUnder(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q2"}}), time.Time{}))

	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q2"}, evidence.SubtypeSAST: {"s1"}}, current.Standing().Findings().BySubtype())
}

func TestApplyVerdictFailOfARunOfOneSubtypeRemovesNothingOfTheOthers(t *testing.T) {
	current := seeded(t, filedUnder(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1", "q2"}, evidence.SubtypeSAST: {"s1"}}))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), filedUnder(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}}), time.Time{}))

	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}, current.Standing().Findings().BySubtype())
}

func TestApplyVerdictFailRemovesWhatASubmittedSubtypeNoLongerHasAndMovesWhatChangedKind(t *testing.T) {
	current := seeded(t, filedUnder(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1", "moved"}}))

	current.ApplyVerdict(offer.Of(outcome(t, "fail"), filedUnder(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"moved"}, evidence.SubtypeSAST: nil}), time.Time{}))

	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"moved"}, evidence.SubtypeSAST: nil}, current.Standing().Findings().BySubtype())
}

func TestApplyVerdictOfTheSameCommitIgnoresARunThatStartedBeforeTheOneTheBaselineStandsFor(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt).StartedAt(evaluatedAt.Add(time.Hour)))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt).StartedAt(evaluatedAt))

	assert.Empty(t, current.Standing().Fingerprints())
	assert.Equal(t, evaluatedAt.Add(time.Hour), current.StandsForRunStartedAt())
}

func TestApplyVerdictOfTheSameCommitAppliesARunThatStartedLater(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt).StartedAt(evaluatedAt))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt).StartedAt(evaluatedAt.Add(time.Minute)))

	assert.Empty(t, current.Standing().Fingerprints())
	assert.Equal(t, evaluatedAt.Add(time.Minute), current.StandsForRunStartedAt())
}

func TestAnOfferWithoutTheStartOfItsRunDoesNotMoveTheStartTheBaselineStandsFor(t *testing.T) {
	current := seeded(t, snap([]string{"x"}, nil, standing.Unmeasured()))
	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{"x"}, nil, standing.Unmeasured()), evaluatedAt).StartedAt(evaluatedAt))

	current.ApplyVerdict(offer.Of(outcome(t, "pass"), snap([]string{}, nil, standing.Unmeasured()), evaluatedAt))

	assert.Equal(t, evaluatedAt, current.StandsForRunStartedAt())
}
