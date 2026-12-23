package baseline_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/shared/domain/failure"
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
		return standing.New(fingerprints, standing.UnknownViolations(), coverage)
	}
	return standing.New(fingerprints, standing.KnownViolations(violations), coverage)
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
	result, err := verdict.ReconstituteResult(value, nil, evaluatedAt)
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

	got, err := baseline.Reconstitute(testTenant, testProject, branchOf(t, "release"), stored, 7)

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
			_, err := baseline.Reconstitute(testCase.tenant, testProject, testCase.branch, standing.Standing{}, testCase.version)

			require.ErrorIs(t, err, baseline.ErrInvalidBaseline)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestReconstituteRejectsZeroProject(t *testing.T) {
	_, err := baseline.Reconstitute(testTenant, projectvo.ProjectID{}, branchOf(t, "main"), standing.Standing{}, 1)

	require.ErrorIs(t, err, baseline.ErrInvalidBaseline)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestApplyVerdictPassReplacesTheStanding(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, []string{"old-v"}, coverageOf(t, 70)))

	current.ApplyVerdict(outcome(t, "pass"), snap([]string{"new"}, []string{"new-v"}, coverageOf(t, 90)))

	assert.Equal(t, []string{"new"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"new-v"}, current.Standing().ViolationIDs())
	percent, _ := current.Standing().Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001)
}

func TestApplyVerdictPassKeepsKnownCoverageWhenTheRunCouldNotMeasureIt(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, nil, coverageOf(t, 70)))

	current.ApplyVerdict(outcome(t, "pass"), snap([]string{"new"}, nil, standing.Unmeasured()))

	assert.Equal(t, []string{"new"}, current.Standing().Fingerprints())
	percent, measured := current.Standing().Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 70, percent, 0.001)
}

func TestApplyVerdictPassKeepsKnownViolationsWhenTheRunDidNotEvaluateThem(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, []string{"old-v"}, standing.Unmeasured()))

	current.ApplyVerdict(outcome(t, "pass"), snap([]string{"new"}, nil, standing.Unmeasured()))

	assert.True(t, current.Standing().Violations().IsKnown())
	assert.Equal(t, []string{"old-v"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictPassRecordsAnEvaluatedEmptyListOfViolations(t *testing.T) {
	current := seeded(t, snap([]string{"old"}, []string{"old-v"}, standing.Unmeasured()))

	current.ApplyVerdict(outcome(t, "pass"), snap([]string{"new"}, []string{}, standing.Unmeasured()))

	assert.True(t, current.Standing().Violations().IsKnown())
	assert.Empty(t, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailKeepsKnownViolationsWhenTheRunDidNotEvaluateThem(t *testing.T) {
	current := seeded(t, snap([]string{"fp"}, []string{"v1"}, standing.Unmeasured()))

	current.ApplyVerdict(outcome(t, "fail"), snap([]string{"fp"}, nil, standing.Unmeasured()))

	assert.Equal(t, []string{"v1"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailNeverMakesUnknownViolationsKnown(t *testing.T) {
	current := seeded(t, snap([]string{"fp"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(outcome(t, "fail"), snap([]string{"fp"}, []string{"v1"}, standing.Unmeasured()))

	assert.False(t, current.Standing().Violations().IsKnown())
	assert.Empty(t, current.Standing().ViolationIDs())
}

func TestApplyVerdictPassMakesUnknownViolationsKnown(t *testing.T) {
	current := seeded(t, snap([]string{"fp"}, nil, standing.Unmeasured()))

	current.ApplyVerdict(outcome(t, "pass"), snap([]string{"fp"}, []string{"v1"}, standing.Unmeasured()))

	assert.True(t, current.Standing().Violations().IsKnown())
	assert.Equal(t, []string{"v1"}, current.Standing().ViolationIDs())
}

func TestApplyVerdictFailOnlyShrinksTheStanding(t *testing.T) {
	current := seeded(t, snap([]string{"fp1", "fp2"}, []string{"v1", "v2"}, coverageOf(t, 70)))

	current.ApplyVerdict(outcome(t, "fail"), snap([]string{"fp2", "fp3"}, []string{"v3"}, coverageOf(t, 10)))

	assert.Equal(t, []string{"fp2"}, current.Standing().Fingerprints())
	assert.Empty(t, current.Standing().ViolationIDs())
	percent, _ := current.Standing().Coverage().Percent()
	assert.InDelta(t, 70, percent, 0.001, "a failing run does not move the coverage")
}

func TestApplyVerdictDoesNotChangeTheVersion(t *testing.T) {
	current, err := baseline.Reconstitute(testTenant, testProject, branchOf(t, "main"), snap([]string{"a"}, nil, standing.Unmeasured()), 4)
	require.NoError(t, err)

	current.ApplyVerdict(outcome(t, "pass"), snap([]string{"b"}, nil, standing.Unmeasured()))

	assert.Equal(t, 4, current.Version())
}

func TestAdoptReplacesTheFindingsAndTheViolationsWithThePublishedOnes(t *testing.T) {
	current := seeded(t, snap([]string{"local"}, []string{"local-v"}, coverageOf(t, 70)))
	published := snap([]string{"remote"}, []string{"remote-v"}, coverageOf(t, 90))

	current.Adopt(published)

	assert.Equal(t, published, current.Standing())
}

func TestAdoptKeepsTheOwnViolationsWhenThePublishedStandingListsNone(t *testing.T) {
	current := seeded(t, snap([]string{"local"}, []string{"local-v"}, standing.Unmeasured()))

	current.Adopt(snap([]string{"remote"}, nil, standing.Unmeasured()))

	assert.Equal(t, []string{"remote"}, current.Standing().Fingerprints())
	assert.Equal(t, []string{"local-v"}, current.Standing().ViolationIDs())
}

func TestAdoptKeepsTheOwnCoverageWhenThePublishedStandingHasNone(t *testing.T) {
	current := seeded(t, snap([]string{"local"}, nil, coverageOf(t, 70)))

	current.Adopt(snap([]string{"remote"}, nil, standing.Unmeasured()))

	percent, measured := current.Standing().Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 70, percent, 0.001)
}

func TestForgetEmptiesTheStandingIncludingViolationsAndCoverage(t *testing.T) {
	current := seeded(t, snap([]string{"local"}, []string{"local-v"}, coverageOf(t, 70)))

	current.Forget()

	assert.True(t, current.Standing().IsEmpty())
	assert.Empty(t, current.Standing().ViolationIDs())
}

func TestCompareClassifiesAgainstTheStanding(t *testing.T) {
	current := seeded(t, snap([]string{"known", "gone"}, nil, standing.Unmeasured()))

	result := current.Compare([]string{"known", "fresh"})

	assert.Equal(t, 1, result.NewCount())
	assert.True(t, result.NewIdentifiers()["fresh"])
	assert.Equal(t, 1, result.ExistingCount())
	assert.Equal(t, 1, result.ResolvedCount())
}

func TestApplyVerdictIncompleteAnalysisLeavesTheStandingUntouched(t *testing.T) {
	first := snap([]string{"fp1", "fp2"}, []string{"v1", "v2"}, coverageOf(t, 70))
	current := seeded(t, first)

	current.ApplyVerdict(incompleteAnalysis(t), snap([]string{"fp2"}, []string{"v1"}, coverageOf(t, 10)))

	assert.Equal(t, first, current.Standing())
}

func findingOf(t *testing.T, fingerprint string) finding.Finding {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	got, err := finding.NewFinding("tool", "rule", finding.SeverityError, "file.go", 1, "message", id)
	require.NoError(t, err)
	return got
}

func TestBaselineClassifySplitsFindingsByWhatItKnows(t *testing.T) {
	known := strings.Repeat("a", 64)
	fresh := strings.Repeat("b", 64)
	gone := strings.Repeat("c", 64)
	stored := seeded(t, snap([]string{known, gone}, nil, standing.Unmeasured()))

	result := stored.Classify([]finding.Finding{findingOf(t, known), findingOf(t, fresh)})

	require.Len(t, result.NewFindings(), 1)
	assert.Equal(t, fresh, result.NewFindings()[0].ID().Value())
	require.Len(t, result.ExistingFindings(), 1)
	assert.Equal(t, known, result.ExistingFindings()[0].ID().Value())
	assert.Equal(t, 1, result.ResolvedCount())
}

func TestBaselineClassifyIgnoresStoredFingerprintsThatAreNotValid(t *testing.T) {
	fresh := strings.Repeat("b", 64)
	stored := seeded(t, snap([]string{""}, nil, standing.Unmeasured()))

	result := stored.Classify([]finding.Finding{findingOf(t, fresh)})

	assert.Len(t, result.NewFindings(), 1)
	assert.Empty(t, result.ExistingFindings())
}

func TestBaselineWithoutHistoryClassifiesEveryFindingAsNew(t *testing.T) {
	result := baseline.Baseline{}.Classify([]finding.Finding{findingOf(t, strings.Repeat("a", 64))})

	assert.Len(t, result.NewFindings(), 1)
	assert.Empty(t, result.ExistingFindings())
	assert.Zero(t, result.ResolvedCount())
}

func TestCompareViolationsClassifiesAgainstTheKnownViolations(t *testing.T) {
	known := seeded(t, snap(nil, []string{"rule:a:b", "rule:c:d"}, standing.Unmeasured()))

	classified := known.CompareViolations([]string{"rule:a:b", "rule:e:f"})

	assert.Equal(t, map[string]bool{"rule:e:f": true}, classified.NewIdentifiers())
	assert.Equal(t, 1, classified.ExistingCount())
	assert.Equal(t, 1, classified.ResolvedCount())
}

func TestCompareViolationsCountsEveryViolationAsNewWhenTheBaselineDoesNotKnowThem(t *testing.T) {
	unknown := seeded(t, snap([]string{"fp"}, nil, standing.Unmeasured()))

	classified := unknown.CompareViolations([]string{"rule:a:b"})

	assert.Equal(t, map[string]bool{"rule:a:b": true}, classified.NewIdentifiers())
	assert.Zero(t, classified.ResolvedCount())
}
